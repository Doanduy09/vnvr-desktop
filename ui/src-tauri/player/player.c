#include "player.h"
#include <libavcodec/avcodec.h>
#include <libavformat/avformat.h>
#include <libavutil/log.h>
#include <libavutil/hwcontext.h>
#include <libavutil/time.h>
#include <pthread.h>
#include <stdatomic.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

struct Player {
    char *url;
    AVBufferRef *hwdevice;
    int hwformat;
    player_frame_fn fn;
    void *ctx;
    pthread_t thread;
    pthread_mutex_t lock;
    PlayerStats stats;
    AVFrame *last; // for player_grab; under lock
    int fatal;     // decoder thread only: no use reading on
    long packets;  // where this session ends
    atomic_int stop, finished;
    atomic_int hold; // ms
    // When stream time 0 came in, or would have, in ms (package mediaclock of the
    // core does the same): the least delayed picture of the last seconds says it.
    int64_t zero, zero_before, zero_since;
};

#define MAX_HOLD 1000
#define MAX_WAITING 256
#define CLOCK_WINDOW 5000

static int64_t now_ms(void) { return av_gettime_relative() / 1000; }

// Player's thread only.
static void clock_add(Player *p, int64_t media, int64_t now) {
    int64_t zero = now - media;
    if (!p->zero_since || now - p->zero_since > 2 * CLOCK_WINDOW) {
        p->zero = p->zero_before = zero;
        p->zero_since = now;
    } else if (now - p->zero_since > CLOCK_WINDOW) {
        p->zero_before = p->zero;
        p->zero = zero;
        p->zero_since = now;
    } else if (zero < p->zero) p->zero = zero;
}

// FFmpeg's MP4 reader keeps some 200 bytes for every packet until the stream is
// closed: gigabytes on a wall left on for days. So a session ends after this
// many packets (hours), each tile at another time; the page opens the next one
// under the last picture.
#ifndef SESSION_PACKETS
#define SESSION_PACKETS 300000
#endif

static int interrupted(void *arg) { return atomic_load(&((Player *)arg)->stop); }

static void set_error(Player *p, const char *what, int err) {
    char msg[96] = "";
    if (err) av_strerror(err, msg, sizeof msg);
    pthread_mutex_lock(&p->lock);
    snprintf(p->stats.error, sizeof p->stats.error, "%s%s%s", what, err ? ": " : "", msg);
    pthread_mutex_unlock(&p->lock);
}

#ifdef _WIN32
// The number of pictures the stream says it keeps (its DPB), 0 when unknown.
typedef struct { const uint8_t *p; int size, pos; } Bits;
static unsigned bits(Bits *b, int n) {
    unsigned v = 0;
    while (n--) {
        v <<= 1;
        if (b->pos < b->size * 8) v |= (b->p[b->pos >> 3] >> (7 - (b->pos & 7))) & 1;
        b->pos++;
    }
    return v;
}
static unsigned ue(Bits *b) {
    int zeros = 0;
    while (zeros < 31 && !bits(b, 1)) zeros++;
    return (1u << zeros) - 1 + bits(b, zeros);
}

static int hevc_sps_dpb(const uint8_t *nal, int size) {
    uint8_t rbsp[512];
    int n = 0;
    for (int i = 2; i < size && n < (int)sizeof rbsp; i++) { // past the NAL header
        if (i >= 4 && nal[i] == 3 && !nal[i - 1] && !nal[i - 2]) continue;
        rbsp[n++] = nal[i];
    }
    Bits b = {rbsp, n, 0};
    bits(&b, 4);
    int layers = bits(&b, 3), profile[8] = {0}, level[8] = {0};
    bits(&b, 1);
    b.pos += 96; // general profile, tier and level
    for (int i = 0; i < layers; i++) { profile[i] = bits(&b, 1); level[i] = bits(&b, 1); }
    if (layers) b.pos += 2 * (8 - layers);
    for (int i = 0; i < layers; i++) b.pos += profile[i] * 88 + level[i] * 8;
    ue(&b);
    if (ue(&b) == 3) bits(&b, 1);
    ue(&b); ue(&b);
    if (bits(&b, 1)) { ue(&b); ue(&b); ue(&b); ue(&b); }
    ue(&b); ue(&b); ue(&b);
    int all = bits(&b, 1), dpb = 0;
    for (int i = all ? 0 : layers; i <= layers; i++) {
        int d = ue(&b) + 1;
        ue(&b); ue(&b);
        if (d > dpb) dpb = d;
    }
    return b.pos <= n * 8 && dpb <= 16 ? dpb : 0;
}

static int stream_dpb(const AVCodecContext *c) {
    if (c->codec_id == AV_CODEC_ID_H264) return c->refs > 0 ? c->refs + c->has_b_frames + 1 : 0;
    const uint8_t *x = c->extradata;
    int size = c->extradata_size;
    if (c->codec_id != AV_CODEC_ID_HEVC || size < 8) return 0;
    if (x[0] == 1) { // hvcC
        if (size < 23) return 0;
        int at = 23;
        for (int a = 0; a < x[22] && at + 3 <= size; a++) {
            int type = x[at] & 0x3f, count = x[at + 1] << 8 | x[at + 2];
            at += 3;
            for (int i = 0; i < count && at + 2 <= size; i++) {
                int len = x[at] << 8 | x[at + 1];
                at += 2;
                if (at + len > size) return 0;
                if (type == 33) return hevc_sps_dpb(x + at, len);
                at += len;
            }
        }
    } else { // start codes
        for (int i = 0; i + 5 < size; i++)
            if (!x[i] && !x[i + 1] && x[i + 2] == 1 && ((x[i + 3] >> 1) & 0x3f) == 33)
                return hevc_sps_dpb(x + i + 3, size - i - 3);
    }
    return 0;
}

// FFmpeg allocates for the worst case (about 25 surfaces for H.265, 8 MB each at
// 5 MP). The stream's own DPB plus the picture kept for redrawing is enough.
static void small_pool(AVCodecContext *c) {
    AVBufferRef *ref = NULL;
    av_buffer_unref(&c->hw_frames_ctx);
    if (avcodec_get_hw_frames_parameters(c, c->hw_device_ctx, AV_PIX_FMT_D3D11, &ref) < 0) return;
    AVHWFramesContext *f = (AVHWFramesContext *)ref->data;
    int dpb = stream_dpb(c);
    if (dpb > 0 && dpb + 4 < f->initial_pool_size) f->initial_pool_size = dpb + 4;
    if (av_hwframe_ctx_init(ref) < 0) { av_buffer_unref(&ref); return; }
    c->hw_frames_ctx = ref;
}
#endif

static enum AVPixelFormat pick_format(AVCodecContext *c, const enum AVPixelFormat *fmts) {
    Player *p = c->opaque;
    for (const enum AVPixelFormat *f = fmts; *f != AV_PIX_FMT_NONE; f++)
        if (p->hwdevice && *f == p->hwformat) {
#ifdef _WIN32
            small_pool(c);
#endif
            return *f;
        }
    // The CPU is not up to a wall of H.265: the app plays it its other way.
    set_error(p, "no hardware decoder for this video", 0);
    p->fatal = 1;
    return AV_PIX_FMT_NONE;
}

static void deliver(Player *p, AVFrame *f, AVRational tb) {
    int drawn = p->fn(p->ctx, f);
    int64_t behind = 0;
    if (p->zero_since && f->best_effort_timestamp != AV_NOPTS_VALUE) {
        int64_t zero = p->zero < p->zero_before ? p->zero : p->zero_before;
        behind = now_ms() - zero - av_rescale_q(f->best_effort_timestamp, tb, (AVRational){1, 1000});
        if (behind < 0 || behind > 60000) behind = 0;
    }
    pthread_mutex_lock(&p->lock);
    if (drawn) {
        p->stats.frames++;
        p->stats.width = f->width;
        p->stats.height = f->height;
        p->stats.behind = (int)behind;
        p->stats.error[0] = 0;
    }
    av_frame_unref(p->last);
    av_frame_ref(p->last, f);
    pthread_mutex_unlock(&p->lock);
}

// One session: open, decode until the stream ends, an error or stop.
static void session(Player *p) {
    // Video that waits for its time (player_hold), oldest first, and when it came.
    AVPacket *waiting[MAX_WAITING];
    int64_t came[MAX_WAITING];
    int first = 0, count = 0;
    AVFormatContext *fc = avformat_alloc_context();
    AVCodecContext *cc = NULL;
    AVPacket *pkt = av_packet_alloc();
    AVFrame *frame = av_frame_alloc();
    AVDictionary *opts = NULL;
    fc->interrupt_callback = (AVIOInterruptCB){interrupted, p};
    av_dict_set(&opts, "rw_timeout", "10000000", 0);
    av_dict_set(&opts, "fflags", "nobuffer", 0);
    av_dict_set(&opts, "analyzeduration", "500000", 0);
    int err = avformat_open_input(&fc, p->url, NULL, &opts);
    av_dict_free(&opts);
    if (err < 0) { set_error(p, "open", err); goto done; }
    if ((err = avformat_find_stream_info(fc, NULL)) < 0) { set_error(p, "probe", err); goto done; }
    const AVCodec *codec = NULL;
    int v = av_find_best_stream(fc, AVMEDIA_TYPE_VIDEO, -1, -1, &codec, 0);
    if (v < 0 || !codec) { set_error(p, "no video stream", v); goto done; }
    cc = avcodec_alloc_context3(codec);
    avcodec_parameters_to_context(cc, fc->streams[v]->codecpar);
    cc->opaque = p;
    cc->get_format = pick_format;
    cc->flags |= AV_CODEC_FLAG_LOW_DELAY;
    cc->thread_count = 1;
    cc->pkt_timebase = fc->streams[v]->time_base;
    if (p->hwdevice) cc->hw_device_ctx = av_buffer_ref(p->hwdevice);
    if ((err = avcodec_open2(cc, codec, NULL)) < 0) { set_error(p, "decoder", err); goto done; }

    pthread_mutex_lock(&p->lock);
    for (unsigned i = 0; i < fc->nb_streams; i++)
        if (fc->streams[i]->codecpar->codec_type == AVMEDIA_TYPE_AUDIO) p->stats.audio = 1;
    pthread_mutex_unlock(&p->lock);

    while (!atomic_load(&p->stop)) {
        if ((err = av_read_frame(fc, pkt)) < 0) { set_error(p, "read", err); break; }
        pthread_mutex_lock(&p->lock);
        p->stats.bytes += pkt->size;
        pthread_mutex_unlock(&p->lock);
        if (pkt->stream_index == v) {
            AVRational tb = fc->streams[v]->time_base;
            int64_t now = now_ms();
            if (pkt->dts != AV_NOPTS_VALUE) clock_add(p, av_rescale_q(pkt->dts, tb, (AVRational){1, 1000}), now);
            AVPacket *kept = av_packet_alloc();
            av_packet_move_ref(kept, pkt);
            int last = (first + count++) % MAX_WAITING;
            waiting[last] = kept;
            came[last] = now;
            int hold = atomic_load(&p->hold);
            while (count && !p->fatal && (came[first] + hold <= now || count == MAX_WAITING)) {
                AVPacket *next = waiting[first];
                first = (first + 1) % MAX_WAITING;
                count--;
                err = avcodec_send_packet(cc, next);
                av_packet_free(&next);
                if (p->fatal) break; // keeps the reason
                if (err < 0 && err != AVERROR(EAGAIN)) set_error(p, "decode", err);
                while (avcodec_receive_frame(cc, frame) >= 0) {
                    deliver(p, frame, tb);
                    av_frame_unref(frame);
                }
            }
            if (p->fatal) break;
        }
        av_packet_unref(pkt);
        if (--p->packets <= 0) { set_error(p, "time for a new session", 0); break; }
    }
done:
    for (; count; count--, first = (first + 1) % MAX_WAITING) av_packet_free(&waiting[first]);
    av_frame_free(&frame);
    av_packet_free(&pkt);
    avcodec_free_context(&cc);
    avformat_close_input(&fc);
}

// The ticket is single-use: when the stream is over the page asks the core for
// another one. The renderer keeps the last picture meanwhile.
static void *run(void *arg) {
    Player *p = arg;
    session(p);
    pthread_mutex_lock(&p->lock);
    p->stats.ended = 1;
    pthread_mutex_unlock(&p->lock);
    atomic_store(&p->finished, 1);
    return NULL;
}

Player *player_start(const char *url, AVBufferRef *hwdevice, int hwformat, player_frame_fn fn, void *ctx) {
    av_log_set_level(AV_LOG_FATAL); // a camera joined mid-stream complains, harmlessly
    static atomic_int turn;
    Player *p = calloc(1, sizeof *p);
    p->packets = SESSION_PACKETS - (long)(SESSION_PACKETS / 48) * (atomic_fetch_add(&turn, 1) % 16);
    p->url = strdup(url);
    p->hwdevice = hwdevice;
    p->hwformat = hwformat;
    p->fn = fn;
    p->ctx = ctx;
    p->last = av_frame_alloc();
    pthread_mutex_init(&p->lock, NULL);
    pthread_create(&p->thread, NULL, run, p);
    return p;
}

void player_stats(Player *p, PlayerStats *out) {
    pthread_mutex_lock(&p->lock);
    *out = p->stats;
    pthread_mutex_unlock(&p->lock);
}

void player_hold(Player *p, int ms) { atomic_store(&p->hold, ms < 0 ? 0 : ms > MAX_HOLD ? MAX_HOLD : ms); }

void player_fail(Player *p, const char *why) { set_error(p, why, 0); }

static uint8_t clamp8(int v) { return v < 0 ? 0 : v > 255 ? 255 : (uint8_t)v; }

uint8_t *player_grab(Player *p, int max_width, int *width, int *height) {
    AVFrame *f = av_frame_alloc(), *sw = av_frame_alloc();
    uint8_t *out = NULL;
    pthread_mutex_lock(&p->lock);
    if (p->last->buf[0]) av_frame_ref(f, p->last);
    pthread_mutex_unlock(&p->lock);
    if (!f->buf[0] || av_hwframe_transfer_data(sw, f, 0) < 0) goto done;
    int deep = sw->format == AV_PIX_FMT_P010; // 10 bit in the high bits
    if (!deep && sw->format != AV_PIX_FMT_NV12) goto done;
    // The camera's matrix, BT.709 when it does not say, as the renderers do.
    int old = f->colorspace == AVCOL_SPC_SMPTE170M || f->colorspace == AVCOL_SPC_BT470BG;
    int rv = old ? 409 : 459, gu = old ? 100 : 55, gv = old ? 208 : 136, bu = old ? 516 : 541;
    int full = f->color_range == AVCOL_RANGE_JPEG;
    if (full) { rv = old ? 359 : 403; gu = old ? 88 : 48; gv = old ? 183 : 120; bu = old ? 454 : 475; }
    int w = f->width, h = f->height;
    if (max_width > 0 && w > max_width) { h = (int)((int64_t)h * max_width / w); w = max_width; }
    if (w < 1 || h < 1 || !(out = malloc((size_t)w * h * 4))) goto done;
    for (int y = 0; y < h; y++) {
        int sy = (int)((int64_t)y * f->height / h);
        const uint8_t *ly = sw->data[0] + sy * sw->linesize[0], *lc = sw->data[1] + sy / 2 * sw->linesize[1];
        uint8_t *d = out + (size_t)y * w * 4;
        for (int x = 0; x < w; x++, d += 4) {
            int sx = (int)((int64_t)x * f->width / w), cx = sx & ~1;
            int l = (deep ? ly[2 * sx + 1] : ly[sx]);
            l = full ? 256 * l : 298 * (l - 16);
            int u = (deep ? lc[2 * cx + 1] : lc[cx]) - 128, v = (deep ? lc[2 * cx + 3] : lc[cx + 1]) - 128;
            d[0] = clamp8((l + rv * v + 128) >> 8);
            d[1] = clamp8((l - gu * u - gv * v + 128) >> 8);
            d[2] = clamp8((l + bu * u + 128) >> 8);
            d[3] = 255;
        }
    }
    *width = w;
    *height = h;
done:
    av_frame_free(&f);
    av_frame_free(&sw);
    return out;
}

void player_quit(Player *p) { atomic_store(&p->stop, 1); }

int player_finished(Player *p) { return atomic_load(&p->finished); }

void player_stop(Player *p) {
    player_quit(p);
    pthread_join(p->thread, NULL);
    pthread_mutex_destroy(&p->lock);
    av_frame_free(&p->last);
    av_buffer_unref(&p->hwdevice);
    free(p->url);
    free(p);
}
