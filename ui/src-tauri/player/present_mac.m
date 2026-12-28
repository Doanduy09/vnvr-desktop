// macOS: the video is an NSView under the (transparent) WKWebView; frames from
// VideoToolbox go to an AVSampleBufferDisplayLayer, which the system scales and
// colour-converts. All functions except the frame callback run on the main thread.
#import <AVFoundation/AVFoundation.h>
#import <Cocoa/Cocoa.h>
#import <CoreMedia/CoreMedia.h>
#import <QuartzCore/QuartzCore.h>
#import <WebKit/WebKit.h>
#include <libavutil/hwcontext.h>
#include <libavutil/pixfmt.h>
#include "player.h"

#define SLOTS 128 // 64 for each of two windows (native_player.rs)

typedef struct {
    Player *player;
    void *view;  // NSView, retained: clips the layer to the tile
    void *layer; // AVSampleBufferDisplayLayer, retained
} Slot;

static Slot slots[SLOTS];

static int on_frame(void *ctx, AVFrame *f) {
    AVSampleBufferDisplayLayer *layer = (__bridge AVSampleBufferDisplayLayer *)ctx;
    if (f->format != AV_PIX_FMT_VIDEOTOOLBOX) return 0;
    int ok = 0;
    @autoreleasepool {
        CVPixelBufferRef px = (CVPixelBufferRef)f->data[3];
        // Most cameras do not say; the system would then guess BT.601, the webview BT.709.
        if (f->colorspace == AVCOL_SPC_UNSPECIFIED) {
            CVBufferSetAttachment(px, kCVImageBufferYCbCrMatrixKey, kCVImageBufferYCbCrMatrix_ITU_R_709_2, kCVAttachmentMode_ShouldPropagate);
            CVBufferSetAttachment(px, kCVImageBufferColorPrimariesKey, kCVImageBufferColorPrimaries_ITU_R_709_2, kCVAttachmentMode_ShouldPropagate);
            CVBufferSetAttachment(px, kCVImageBufferTransferFunctionKey, kCVImageBufferTransferFunction_ITU_R_709_2, kCVAttachmentMode_ShouldPropagate);
        }
        CMVideoFormatDescriptionRef desc = NULL;
        CMSampleBufferRef sample = NULL;
        CMSampleTimingInfo timing = {kCMTimeInvalid, CMClockGetTime(CMClockGetHostTimeClock()), kCMTimeInvalid};
        if (CMVideoFormatDescriptionCreateForImageBuffer(NULL, px, &desc) != noErr) return 0;
        if (CMSampleBufferCreateReadyWithImageBuffer(NULL, px, desc, &timing, &sample) == noErr) {
            CFArrayRef att = CMSampleBufferGetSampleAttachmentsArray(sample, true);
            CFDictionarySetValue((CFMutableDictionaryRef)CFArrayGetValueAtIndex(att, 0),
                                 kCMSampleAttachmentKey_DisplayImmediately, kCFBooleanTrue);
            if (layer.status == AVQueuedSampleBufferRenderingStatusFailed) [layer flush];
            [layer enqueueSampleBuffer:sample];
            [CATransaction flush]; // this thread has no run loop
            ok = layer.status != AVQueuedSampleBufferRenderingStatusFailed;
            CFRelease(sample);
        }
        CFRelease(desc);
    }
    return ok;
}

// web: the WKWebView. bg: the app's background, painted by the window now that
// the page lets it through.
void vnvr_player_prepare(void *web, double r, double g, double b) {
    WKWebView *wv = (__bridge WKWebView *)web;
    [wv setValue:@NO forKey:@"drawsBackground"];
    wv.window.backgroundColor = [NSColor colorWithSRGBRed:r green:g blue:b alpha:1];
}

int vnvr_player_open(int slot, void *web, const char *url) {
    if (slot < 0 || slot >= SLOTS || slots[slot].player) return 0;
    WKWebView *wv = (__bridge WKWebView *)web;
    NSView *view = [[NSView alloc] initWithFrame:NSZeroRect];
    view.wantsLayer = YES;
    view.layer.masksToBounds = YES;
    view.layer.backgroundColor = NSColor.blackColor.CGColor;
    AVSampleBufferDisplayLayer *layer = [AVSampleBufferDisplayLayer new];
    layer.videoGravity = AVLayerVideoGravityResize;
    [view.layer addSublayer:layer];
    view.hidden = YES;
    [wv.superview addSubview:view positioned:NSWindowBelow relativeTo:wv];
    AVBufferRef *hw = NULL;
    av_hwdevice_ctx_create(&hw, AV_HWDEVICE_TYPE_VIDEOTOOLBOX, NULL, NULL, 0);
    slots[slot].view = (void *)CFBridgingRetain(view);
    slots[slot].layer = (void *)CFBridgingRetain(layer);
    slots[slot].player = player_start(url, hw, AV_PIX_FMT_VIDEOTOOLBOX, on_frame, slots[slot].layer);
    return 1;
}

// x, y, w, h: the tile in the page's CSS pixels. zs, zx, zy: digital zoom, as
// lib/zoom.svelte.ts. aspect: the shape to keep, 0 to fill the tile. When part
// of the tile is scrolled out of sight, x, y, w, h are what is left: it starts
// at cx, cy of a tile of tw by th. page: the page's height, less than the
// webview's when that also lies under the title bar.
void vnvr_player_layout(int slot, void *web, double x, double y, double w, double h, double radius,
                        double zs, double zx, double zy, double aspect,
                        double cx, double cy, double tw, double th, double page, int visible) {
    if (slot < 0 || slot >= SLOTS || !slots[slot].player) return;
    WKWebView *wv = (__bridge WKWebView *)web;
    NSView *view = (__bridge NSView *)slots[slot].view;
    AVSampleBufferDisplayLayer *layer = (__bridge AVSampleBufferDisplayLayer *)slots[slot].layer;
    [CATransaction begin];
    [CATransaction setDisableActions:YES];
    view.hidden = !visible || w < 1 || h < 1;
    double under = wv.bounds.size.height - page;
    if (page <= 0 || under < 0 || under > 100) under = 0; // e.g. a resize the page has not seen yet
    view.frame = [wv convertRect:NSMakeRect(x, y + under, w, h) toView:wv.superview];
    view.layer.cornerRadius = radius;
    double dx = 0, dy = 0, dw = tw, dh = th;
    if (aspect > 0 && th >= 1) {
        if (tw / th > aspect) { dw = th * aspect; dx = (tw - dw) / 2; }
        else { dh = tw / aspect; dy = (th - dh) / 2; }
    }
    double top = (dy - zy * th) * zs - cy;
    layer.frame = CGRectMake((dx - zx * tw) * zs - cx, h - top - dh * zs, dw * zs, dh * zs);
    [CATransaction commit];
}

int vnvr_player_stats(int slot, long long *frames, long long *bytes, int *width, int *height, int *audio, int *behind, int *ended, char *error, int n) {
    if (slot < 0 || slot >= SLOTS || !slots[slot].player) return 0;
    PlayerStats st;
    player_stats(slots[slot].player, &st);
    *frames = st.frames;
    *bytes = st.bytes;
    *width = st.width;
    *height = st.height;
    *audio = st.audio;
    *behind = st.behind;
    *ended = st.ended;
    snprintf(error, n, "%s", st.error);
    return 1;
}

void vnvr_player_hold(int slot, int ms) {
    if (slot >= 0 && slot < SLOTS && slots[slot].player) player_hold(slots[slot].player, ms);
}

// The caller frees the picture with free().
unsigned char *vnvr_player_grab(int slot, int max_width, int *width, int *height) {
    if (slot < 0 || slot >= SLOTS || !slots[slot].player) return NULL;
    return player_grab(slots[slot].player, max_width, width, height);
}

// The view goes at once; the thread may be waiting for the network, so it is
// joined away from the main thread.
void vnvr_player_close(int slot) {
    if (slot < 0 || slot >= SLOTS || !slots[slot].player) return;
    Player *player = slots[slot].player;
    void *layer = slots[slot].layer;
    NSView *view = CFBridgingRelease(slots[slot].view);
    [view removeFromSuperview];
    slots[slot] = (Slot){0};
    player_quit(player);
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_UTILITY, 0), ^{
        player_stop(player);
        dispatch_async(dispatch_get_main_queue(), ^{ CFRelease(layer); });
    });
}
