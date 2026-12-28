// Windows: vnvr-player.exe, one process for all tiles. It makes a child window of
// the app's window for each, below the (transparent) WebView2, decodes with
// D3D11VA and scales with the D3D11 video processor straight from the decoder's
// texture.
//
//   vnvr-player.exe <parent HWND>
//
// stdin:  open <slot> <url> | layout <slot> x y w h radius zs zx zy aspect cx cy tw th visible
//         (physical pixels; aspect: the shape to keep, 0 fills; x y w h
//         is the part in sight, from cx cy of a tile of tw by th) | close <slot>. The URL comes here and not on the
//         command line: it carries a ticket. End of stdin closes the player.
//         grab <slot> <max width, 0: full size> | hold <slot> <ms>
// stdout: "stats <slot> <frames> <bytes> <width> <height> <audio> <behind> <ended> <error>"
//         once a second, "log ..." lines, and for each grab
//         "picture <slot> <width> <height> <n>" followed by n bytes of RGBA (n 0:
//         no picture). No address is ever printed.
//
// Two threads meet here: the control thread owns the windows and each tile's
// player thread draws. DXGI may send messages to a window's thread while it
// makes or resizes a swap chain, so the control thread never blocks on the
// device lock nor on a player that is ending: it tries, or pumps.
#define COBJMACROS
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <d3d11.h>
#include <dxgi1_4.h>
#include <d3d10.h>
#include <initguid.h>
#include <fcntl.h>
#include <io.h>
#include <pthread.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <libavutil/hwcontext.h>
#include <libavutil/hwcontext_d3d11va.h>
#include "player.h"

#define TILES 64

typedef struct Tile {
    struct Tile *next;       // in g.dying
    int gen;                 // which opening of the slot, for the app
    HWND hwnd;
    Player *player;
    IDXGISwapChain1 *swap;
    ID3D11VideoProcessorEnumerator *penum;
    ID3D11VideoProcessor *proc;
    int in_w, in_h, out_w, out_h;
    double zs, zx, zy, aspect; // these: under g.small
    int cx, cy, tw, th;
    int w, h, radius;        // control thread only
    int visible, covered;
    AVFrame *last; // drawn again after a resize or zoom; under g.lock
} Tile;

// One device for every tile: a process each cost about 150 MB apiece.
static struct {
    HWND control, parent;
    DWORD thread;             // the control thread
    ID3D11Device *dev;
    ID3D11DeviceContext *ctx;
    ID3D11VideoDevice *vdev;
    ID3D11VideoContext *vctx;
    AVBufferRef *hw;
    CRITICAL_SECTION lock;    // the device context, shared with the decoders
    CRITICAL_SECTION small;   // never held over a DXGI call
    Tile *tiles[TILES];
    Tile *dying;              // closed, their threads not yet done
} g;

#define WM_REDRAW (WM_APP + 1)
#define WM_LINE (WM_APP + 2)

// Answers messages other threads send to our windows, without taking posted ones.
static void pump(void) {
    MSG m;
    MsgWaitForMultipleObjects(0, NULL, FALSE, 5, QS_SENDMESSAGE);
    PeekMessageW(&m, NULL, 0, 0, PM_NOREMOVE | PM_QS_SENDMESSAGE);
}
static void enter(void *unused) {
    (void)unused;
    if (GetCurrentThreadId() != g.thread) EnterCriticalSection(&g.lock);
    else while (!TryEnterCriticalSection(&g.lock)) pump();
}
static void leave(void *unused) { (void)unused; LeaveCriticalSection(&g.lock); }

static void out(const char *text, size_t n, const void *data, size_t size) {
    static CRITICAL_SECTION o;
    static LONG ready;
    if (InterlockedCompareExchange(&ready, 1, 0) == 0) { InitializeCriticalSection(&o); InterlockedExchange(&ready, 2); }
    while (InterlockedCompareExchange(&ready, 2, 2) != 2) Sleep(0);
    EnterCriticalSection(&o);
    fwrite(text, 1, n, stdout);
    if (size) fwrite(data, 1, size, stdout);
    fflush(stdout);
    LeaveCriticalSection(&o);
}

static void say(const char *what, HRESULT hr) {
    char line[128];
    out(line, snprintf(line, sizeof line, "log %s 0x%08lx\n", what, (unsigned long)hr), NULL, 0);
    // Driver reset or update, remote desktop: nothing made with this device works
    // again. The app starts a new player when this one is gone.
    if (g.dev && FAILED(ID3D11Device_GetDeviceRemovedReason(g.dev))) ExitProcess(3);
}

static void release(void *p) {
    IUnknown **u = p;
    if (*u) { IUnknown_Release(*u); *u = NULL; }
}

static int size_swapchain(Tile *t, int w, int h) {
    if (w == t->out_w && h == t->out_h && t->swap) return 1;
    release(&t->penum);
    release(&t->proc);
    if (!t->swap) {
        IDXGIDevice *xd = NULL; IDXGIAdapter *ad = NULL; IDXGIFactory2 *fac = NULL;
        ID3D11Device_QueryInterface(g.dev, &IID_IDXGIDevice, (void **)&xd);
        IDXGIDevice_GetAdapter(xd, &ad);
        IDXGIAdapter_GetParent(ad, &IID_IDXGIFactory2, (void **)&fac);
        DXGI_SWAP_CHAIN_DESC1 d = {0};
        d.Width = w; d.Height = h; d.Format = DXGI_FORMAT_B8G8R8A8_UNORM;
        d.SampleDesc.Count = 1; d.BufferUsage = DXGI_USAGE_RENDER_TARGET_OUTPUT;
        d.BufferCount = 2; d.SwapEffect = DXGI_SWAP_EFFECT_FLIP_DISCARD;
        HRESULT hr = IDXGIFactory2_CreateSwapChainForHwnd(fac, (IUnknown *)g.dev, t->hwnd, &d, NULL, NULL, &t->swap);
        release(&xd); release(&ad); release(&fac);
        if (FAILED(hr)) { say("CreateSwapChain", hr); return 0; }
    } else {
        HRESULT hr = IDXGISwapChain1_ResizeBuffers(t->swap, 0, w, h, DXGI_FORMAT_UNKNOWN, 0);
        if (FAILED(hr)) { say("ResizeBuffers", hr); return 0; }
    }
    t->out_w = w; t->out_h = h;
    return 1;
}

// Under g.lock. 1: drawn, or nothing to draw to (a tile without a size).
static int draw(Tile *t, AVFrame *f) {
    RECT rc;
    GetClientRect(t->hwnd, &rc);
    int w = rc.right, h = rc.bottom;
    if (w < 2 || h < 2) return 1;
    if (f->format != AV_PIX_FMT_D3D11 || !size_swapchain(t, w, h)) return 0;
    EnterCriticalSection(&g.small);
    double zs = t->zs, zx = t->zx, zy = t->zy;
    double a = t->aspect;
    int cx = t->cx, cy = t->cy, tw = t->tw, th = t->th;
    LeaveCriticalSection(&g.small);

    ID3D11Texture2D *src = (ID3D11Texture2D *)f->data[0];
    UINT slice = (UINT)(intptr_t)f->data[1];
    D3D11_TEXTURE2D_DESC td;
    ID3D11Texture2D_GetDesc(src, &td);
    if (!t->proc || t->in_w != (int)td.Width || t->in_h != (int)td.Height) {
        release(&t->penum); release(&t->proc);
        D3D11_VIDEO_PROCESSOR_CONTENT_DESC cd = {0};
        cd.InputFrameFormat = D3D11_VIDEO_FRAME_FORMAT_PROGRESSIVE;
        cd.InputWidth = td.Width; cd.InputHeight = td.Height;
        cd.OutputWidth = w; cd.OutputHeight = h;
        cd.Usage = D3D11_VIDEO_USAGE_PLAYBACK_NORMAL;
        HRESULT hr = ID3D11VideoDevice_CreateVideoProcessorEnumerator(g.vdev, &cd, &t->penum);
        if (SUCCEEDED(hr)) hr = ID3D11VideoDevice_CreateVideoProcessor(g.vdev, t->penum, 0, &t->proc);
        if (FAILED(hr)) { say("video processor", hr); release(&t->penum); release(&t->proc); return 0; }
        t->in_w = td.Width; t->in_h = td.Height;
        // The camera's matrix, BT.709 when it does not say; full-range RGB out.
        D3D11_VIDEO_PROCESSOR_COLOR_SPACE in = {0}, out = {0};
        in.YCbCr_Matrix = f->colorspace != AVCOL_SPC_SMPTE170M && f->colorspace != AVCOL_SPC_BT470BG; 
        in.Nominal_Range = f->color_range == AVCOL_RANGE_JPEG ? D3D11_VIDEO_PROCESSOR_NOMINAL_RANGE_0_255 : D3D11_VIDEO_PROCESSOR_NOMINAL_RANGE_16_235;
        out.Nominal_Range = D3D11_VIDEO_PROCESSOR_NOMINAL_RANGE_0_255;
        ID3D11VideoContext_VideoProcessorSetStreamColorSpace(g.vctx, t->proc, 0, &in);
        ID3D11VideoContext_VideoProcessorSetOutputColorSpace(g.vctx, t->proc, &out);
    }

    ID3D11Texture2D *back = NULL;
    ID3D11VideoProcessorInputView *iv = NULL;
    ID3D11VideoProcessorOutputView *ov = NULL;
    HRESULT hr = IDXGISwapChain1_GetBuffer(t->swap, 0, &IID_ID3D11Texture2D, (void **)&back);
    if (FAILED(hr)) { say("GetBuffer", hr); return 0; }
    D3D11_VIDEO_PROCESSOR_INPUT_VIEW_DESC ivd = {0};
    ivd.ViewDimension = D3D11_VPIV_DIMENSION_TEXTURE2D;
    ivd.Texture2D.ArraySlice = slice;
    D3D11_VIDEO_PROCESSOR_OUTPUT_VIEW_DESC ovd = {0};
    ovd.ViewDimension = D3D11_VPOV_DIMENSION_TEXTURE2D;
    hr = ID3D11VideoDevice_CreateVideoProcessorInputView(g.vdev, (ID3D11Resource *)src, t->penum, &ivd, &iv);
    if (SUCCEEDED(hr)) hr = ID3D11VideoDevice_CreateVideoProcessorOutputView(g.vdev, (ID3D11Resource *)back, t->penum, &ovd, &ov);
    if (SUCCEEDED(hr)) {
        // Where the whole picture lies in the zoomed tile, then the part of it
        // inside the tile and the same part of the texture.
        if (zs == 1 && a <= 0) { // the same edges as the window, however both were rounded
            if (abs(w - tw) <= 1) tw = w;
            if (abs(h - th) <= 1) th = h;
        }
        double px = 0, py = 0, pw = tw, ph = th;
        if (a > 0) {
            if ((double)tw / th > a) { pw = th * a; px = (tw - pw) / 2; }
            else { ph = tw / a; py = (th - ph) / 2; }
        }
        px = (px - zx * tw) * zs - cx; py = (py - zy * th) * zs - cy; pw *= zs; ph *= zs;
        double x0 = px > 0 ? px : 0, y0 = py > 0 ? py : 0;
        double x1 = px + pw < w ? px + pw : w, y1 = py + ph < h ? py + ph : h;
        RECT d = {(LONG)(x0 + .5), (LONG)(y0 + .5), (LONG)(x1 + .5), (LONG)(y1 + .5)};
        RECT s = {(LONG)((x0 - px) / pw * f->width), (LONG)((y0 - py) / ph * f->height),
                  (LONG)((x1 - px) / pw * f->width + .5), (LONG)((y1 - py) / ph * f->height + .5)};
        if (s.right > f->width) s.right = f->width;
        if (s.bottom > f->height) s.bottom = f->height;
        if (d.right <= d.left || d.bottom <= d.top || s.right <= s.left || s.bottom <= s.top) { d = (RECT){0, 0, w, h}; s = (RECT){0, 0, f->width, f->height}; }
        ID3D11VideoContext_VideoProcessorSetStreamSourceRect(g.vctx, t->proc, 0, TRUE, &s);
        ID3D11VideoContext_VideoProcessorSetStreamDestRect(g.vctx, t->proc, 0, TRUE, &d);
        RECT all = {0, 0, w, h};
        ID3D11VideoContext_VideoProcessorSetOutputTargetRect(g.vctx, t->proc, TRUE, &all);
        D3D11_VIDEO_PROCESSOR_STREAM st = {0};
        st.Enable = TRUE;
        st.pInputSurface = iv;
        hr = ID3D11VideoContext_VideoProcessorBlt(g.vctx, t->proc, ov, 0, 1, &st);
        if (SUCCEEDED(hr)) hr = IDXGISwapChain1_Present(t->swap, 0, 0);
    }
    if (FAILED(hr)) say("draw", hr);
    release(&iv); release(&ov); release(&back);
    return SUCCEEDED(hr);
}

static int on_frame(void *ctx, AVFrame *f) {
    Tile *t = ctx;
    enter(NULL);
    av_frame_unref(t->last);
    av_frame_ref(t->last, f);
    int ok = draw(t, f);
    leave(NULL);
    return ok;
}

static LRESULT CALLBACK wndproc(HWND h, UINT m, WPARAM w, LPARAM l) {
    Tile *t = (Tile *)GetWindowLongPtrW(h, GWLP_USERDATA);
    if ((m == WM_REDRAW || (m == WM_TIMER && w == 1)) && t) {
        KillTimer(h, 1);
        if (TryEnterCriticalSection(&g.lock)) {
            if (t->last->buf[0]) draw(t, t->last);
            leave(NULL);
        } else SetTimer(h, 1, 10, NULL);
        return 0;
    }
    if (m == WM_NCHITTEST) return HTTRANSPARENT; // clicks belong to the page
    if (m == WM_ERASEBKGND) return 1;
    return DefWindowProcW(h, m, w, l);
}

static void close_tile(int slot) {
    Tile *t = g.tiles[slot];
    if (!t) return;
    g.tiles[slot] = NULL;
    SetWindowLongPtrW(t->hwnd, GWLP_USERDATA, 0);
    ShowWindow(t->hwnd, SW_HIDE);
    player_quit(t->player);
    t->next = g.dying;
    g.dying = t;
    SetTimer(g.control, 2, 30, NULL);
}

// Clears away the closed tiles whose threads are done. Closing does not wait for
// them: a page of tiles would hold up the next one for seconds.
static void reap(void) {
    for (Tile **at = &g.dying; *at;) {
        Tile *t = *at;
        if (!player_finished(t->player)) { at = &t->next; continue; }
        *at = t->next;
        player_stop(t->player);
        enter(NULL);
        release(&t->penum); release(&t->proc); release(&t->swap);
        ID3D11DeviceContext_ClearState(g.ctx);
        ID3D11DeviceContext_Flush(g.ctx);
        leave(NULL);
        DestroyWindow(t->hwnd);
        av_frame_free(&t->last);
        free(t);
    }
    if (!g.dying) KillTimer(g.control, 2);
}

static void open_tile(int slot, const char *args) {
    int gen, used = 0;
    if (sscanf(args, "%d %n", &gen, &used) != 1) return;
    close_tile(slot);
    Tile *t = calloc(1, sizeof *t);
    t->gen = gen;
    t->zs = 1;
    t->radius = -1;
    t->last = av_frame_alloc();
    // No WS_CLIPSIBLINGS: with it the webview above clips the whole window away.
    t->hwnd = CreateWindowExW(WS_EX_NOPARENTNOTIFY, L"VnvrPlayer", L"", WS_CHILD, 0, 0, 16, 9, g.parent, NULL,
                              GetModuleHandleW(NULL), NULL);
    if (!t->hwnd) { say("CreateWindow", HRESULT_FROM_WIN32(GetLastError())); av_frame_free(&t->last); free(t); return; }
    SetWindowLongPtrW(t->hwnd, GWLP_USERDATA, (LONG_PTR)t);
    g.tiles[slot] = t;
    t->player = player_start(args + used, av_buffer_ref(g.hw), AV_PIX_FMT_D3D11, on_frame, t);
}

static void layout_tile(Tile *t, const char *args) {
    int x, y, w, h, radius, cx, cy, tw, th, visible;
    double zs, zx, zy, aspect;
    if (sscanf(args, "%d %d %d %d %d %lf %lf %lf %lf %d %d %d %d %d", &x, &y, &w, &h, &radius, &zs, &zx, &zy, &aspect, &cx, &cy, &tw, &th, &visible) != 14) return;
    if (zs < 1 || tw < 1 || th < 1) { // no size: nothing to show, whatever it says
        t->visible = 0;
        ShowWindow(t->hwnd, SW_HIDE);
        return;
    }
    EnterCriticalSection(&g.small);
    t->zs = zs; t->zx = zx; t->zy = zy; t->aspect = aspect;
    t->cx = cx; t->cy = cy; t->tw = tw; t->th = th;
    LeaveCriticalSection(&g.small);
    t->visible = visible;
    SetWindowPos(t->hwnd, HWND_BOTTOM, x, y, w, h,
                 SWP_NOACTIVATE | (visible ? SWP_SHOWWINDOW : SWP_HIDEWINDOW));
    if (w != t->w || h != t->h || radius != t->radius) {
        t->w = w; t->h = h; t->radius = radius;
        SetWindowRgn(t->hwnd, CreateRoundRectRgn(0, 0, w + 1, h + 1, radius * 2, radius * 2), TRUE);
    }
    PostMessageW(t->hwnd, WM_REDRAW, 0, 0);
}

static void grab(int slot, int max_width) {
    int w = 0, h = 0;
    uint8_t *rgba = g.tiles[slot] ? player_grab(g.tiles[slot]->player, max_width, &w, &h) : NULL;
    // FFmpeg returns with the lock held when it gets no memory for the copy:
    // every decoder would wait for ever.
    if (g.lock.OwningThread == (HANDLE)(uintptr_t)GetCurrentThreadId()) { say("copy", E_OUTOFMEMORY); ExitProcess(5); }
    size_t size = rgba ? (size_t)w * h * 4 : 0;
    char line[64];
    out(line, snprintf(line, sizeof line, "picture %d %d %d %zu\n", slot, w, h, size), rgba, size);
    free(rgba);
}

// A window style can let the webview clip the video away entirely while every
// frame draws without an error: tell the app, it then plays the tile its other way.
static void check_covered(Tile *t) {
    HWND top = GetAncestor(g.parent, GA_ROOT);
    if (!t->visible || !IsWindowVisible(t->hwnd) || IsIconic(top)) { t->covered = 0; return; }
    RECT box, client, mine, both;
    GetWindowRect(g.parent, &client);
    GetWindowRect(t->hwnd, &mine);
    if (!IntersectRect(&both, &client, &mine)) { t->covered = 0; return; }
    HDC dc = GetDC(t->hwnd);
    int region = GetClipBox(dc, &box);
    ReleaseDC(t->hwnd, dc);
    t->covered = region == NULLREGION ? t->covered + 1 : 0;
}

static void command(char *line) {
    char verb[8];
    int slot, used = 0;
    line[strcspn(line, "\r\n")] = 0;
    if (sscanf(line, "%7s %d %n", verb, &slot, &used) < 2 || slot < 0 || slot >= TILES) return;
    if (!strcmp(verb, "open")) open_tile(slot, line + used);
    else if (!strcmp(verb, "close")) close_tile(slot);
    else if (!strcmp(verb, "grab")) grab(slot, atoi(line + used));
    else if (!strcmp(verb, "hold") && g.tiles[slot]) player_hold(g.tiles[slot]->player, atoi(line + used));
    else if (!strcmp(verb, "layout") && g.tiles[slot]) layout_tile(g.tiles[slot], line + used);
}

static void *read_stdin(void *arg) {
    (void)arg;
    static char line[4096];
    while (fgets(line, sizeof line, stdin))
        PostMessageW(g.control, WM_LINE, 0, (LPARAM)strdup(line));
    PostMessageW(g.control, WM_CLOSE, 0, 0);
    Sleep(5000); // main ends the process long before, unless the driver hangs
    ExitProcess(4);
    return NULL;
}

static LRESULT CALLBACK control_proc(HWND h, UINT m, WPARAM w, LPARAM l) {
    if (m == WM_LINE) {
        command((char *)l);
        free((char *)l);
        return 0;
    }
    if (m == WM_CLOSE) { PostQuitMessage(0); return 0; }
    if (m == WM_TIMER && w == 2) { reap(); return 0; }
    if (m == WM_TIMER) {
        if (FAILED(ID3D11Device_GetDeviceRemovedReason(g.dev))) say("device", E_FAIL); // ends the process
        // Also without a tile: the app takes silence for a hang.
        out("alive\n", 6, NULL, 0);
        // Lost when the app's window goes to full screen and back.
        LONG_PTR style = GetWindowLongPtrW(g.parent, GWL_STYLE);
        if (style && !(style & WS_CLIPCHILDREN)) SetWindowLongPtrW(g.parent, GWL_STYLE, style | WS_CLIPCHILDREN);
        for (int i = 0; i < TILES; i++) {
            Tile *t = g.tiles[i];
            if (!t) continue;
            PlayerStats s;
            player_stats(t->player, &s);
            check_covered(t);
            if (t->covered >= 3) { s.ended = 1; snprintf(s.error, sizeof s.error, "the window is covered"); }
            char line[320];
            out(line, snprintf(line, sizeof line, "stats %d %d %lld %lld %d %d %d %d %d %s\n", i, t->gen, (long long)s.frames,
                               (long long)s.bytes, s.width, s.height, s.audio, s.behind, s.ended, s.error), NULL, 0);
        }
        return 0;
    }
    return DefWindowProcW(h, m, w, l);
}

int main(int argc, char **argv) {
    g.parent = argc == 2 ? (HWND)(uintptr_t)_strtoui64(argv[1], NULL, 10) : NULL;
    if (!g.parent) {
        fprintf(stderr, "usage: vnvr-player <parent window>\n");
        return 2;
    }
    g.thread = GetCurrentThreadId();
    InitializeCriticalSection(&g.lock);
    InitializeCriticalSection(&g.small);
    _setmode(_fileno(stdout), _O_BINARY);
    SetProcessDpiAwarenessContext(DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2);

    UINT flags = D3D11_CREATE_DEVICE_VIDEO_SUPPORT | D3D11_CREATE_DEVICE_BGRA_SUPPORT;
    HRESULT hr = D3D11CreateDevice(NULL, D3D_DRIVER_TYPE_HARDWARE, NULL, flags, NULL, 0, D3D11_SDK_VERSION,
                                   &g.dev, NULL, &g.ctx);
    if (FAILED(hr)) { say("D3D11CreateDevice", hr); return 1; }
    hr = ID3D11Device_QueryInterface(g.dev, &IID_ID3D11VideoDevice, (void **)&g.vdev);
    if (SUCCEEDED(hr)) hr = ID3D11DeviceContext_QueryInterface(g.ctx, &IID_ID3D11VideoContext, (void **)&g.vctx);
    if (FAILED(hr)) { say("no video device", hr); return 1; }
    ID3D10Multithread *mt = NULL;
    if (SUCCEEDED(ID3D11Device_QueryInterface(g.dev, &IID_ID3D10Multithread, (void **)&mt))) {
        ID3D10Multithread_SetMultithreadProtected(mt, TRUE);
        release(&mt);
    }

    g.hw = av_hwdevice_ctx_alloc(AV_HWDEVICE_TYPE_D3D11VA);
    AVD3D11VADeviceContext *d3d = ((AVHWDeviceContext *)g.hw->data)->hwctx;
    d3d->device = g.dev;
    ID3D11Device_AddRef(g.dev);
    d3d->lock = enter;
    d3d->unlock = leave;
    if (av_hwdevice_ctx_init(g.hw) < 0) { say("no hardware decoder", E_FAIL); return 1; }

    WNDCLASSW wc = {0};
    wc.lpfnWndProc = wndproc;
    wc.hInstance = GetModuleHandleW(NULL);
    wc.lpszClassName = L"VnvrPlayer";
    RegisterClassW(&wc);
    WNDCLASSW cc = {0};
    cc.lpfnWndProc = control_proc;
    cc.hInstance = wc.hInstance;
    cc.lpszClassName = L"VnvrPlayerControl";
    RegisterClassW(&cc);
    g.control = CreateWindowExW(0, cc.lpszClassName, L"", 0, 0, 0, 0, 0, HWND_MESSAGE, NULL, wc.hInstance, NULL);
    SetTimer(g.control, 1, 1000, NULL);

    pthread_t in;
    SetWindowLongPtrW(g.parent, GWL_STYLE, GetWindowLongPtrW(g.parent, GWL_STYLE) | WS_CLIPCHILDREN);
    pthread_create(&in, NULL, read_stdin, NULL);

    MSG m;
    while (GetMessageW(&m, NULL, 0, 0) > 0) {
        TranslateMessage(&m);
        DispatchMessageW(&m);
    }
    for (int i = 0; i < TILES; i++) close_tile(i);
    while (g.dying) { pump(); reap(); }
    return 0;
}
