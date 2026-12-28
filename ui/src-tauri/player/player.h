// The native player: one H.264/H.265 stream from the core, demuxed and decoded
// on the GPU by libav, each frame handed to a platform renderer.
#pragma once
#include <libavutil/buffer.h>
#include <libavutil/frame.h>

typedef struct Player Player;
// Called on the player's own thread; the frame is only valid during the call.
// Returns 1 when the frame was really drawn: only those count as frames, so the
// app never takes a decoded picture that is not on screen for a playing one.
typedef int (*player_frame_fn)(void *ctx, AVFrame *frame);

typedef struct {
    int64_t frames;  // frames drawn
    int64_t bytes;   // media received
    int width, height;
    int audio;       // 1: the stream carries sound (not played here)
    int behind;      // ms from a picture's arrival to its drawing (0: not known)
    int ended;       // the stream is over; its ticket is used up
    char error[160]; // last error, empty while frames are drawn
} PlayerStats;

// url: the core gateway's loopback address of one ticket, as fragmented MP4.
// hwdevice is owned by the player from here on.
Player *player_start(const char *url, AVBufferRef *hwdevice, int hwformat, player_frame_fn fn, void *ctx);
void player_stats(Player *p, PlayerStats *out);
// Pictures are drawn this many ms after they came (at most MAX_HOLD), so that
// what the AI finds on them is there in time. They wait undecoded.
void player_hold(Player *p, int ms);
void player_fail(Player *p, const char *why); // the renderer's own error
// The last picture as RGBA, at most max_width wide (0: full size). NULL: none.
// The caller frees it.
uint8_t *player_grab(Player *p, int max_width, int *width, int *height);
void player_quit(Player *p);    // asks the thread to end, without waiting
int player_finished(Player *p); // 1: the thread makes no more calls
void player_stop(Player *p);    // quits, joins the thread and frees p
