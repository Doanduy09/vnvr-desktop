# Third-party software in VNVR Desktop

VNVR Desktop is licensed under the GNU Affero General Public License,
version 3 (`LICENSE`, `NOTICE`).
The installers also ship the programs and files below, each under its own
licence. `scripts/build-sidecars` copies this file into the app
(`VNVR.app/Contents/Resources/licenses/` on macOS, `licenses\` in the install
folder on Windows), next to FFmpeg's licence text and build notes.
`scripts/build-server.sh` puts the same files in the VNVR Server for Linux
(`/opt/vnvr/licenses/`), with FFmpeg built for Linux by the same script.

## FFmpeg (`ffmpeg`, `ffmpeg.exe`)

- Licence: GNU Lesser General Public License, version 2.1 or later (LGPL).
  Full text: `ffmpeg-LICENSE.txt`.
- Used by `vnvr-ai` to decode camera video. It runs as a separate program;
  VNVR does not link FFmpeg's libraries.
- Built from the unmodified FFmpeg source release pinned in
  `core/third_party/ffmpeg.lock`, without `--enable-gpl` or
  `--enable-nonfree`, by `scripts/build-ffmpeg`. `ffmpeg-configure.txt`
  gives the version, source URL, its SHA-256 and the exact configure line.
- Source: https://ffmpeg.org/releases/ (the file named in
  `ffmpeg-configure.txt`) and the build script at
  https://github.com/vnvr-app/vnvr-desktop. **Written offer:** for at least
  three years after we last ship a given version, we will provide the
  complete corresponding FFmpeg source for that version, and our build
  script, on request to the VNVR project (open an issue at
  https://github.com/vnvr-app/vnvr-desktop/issues), at no charge beyond the
  cost of delivery.
- You may replace `ffmpeg` with your own build of FFmpeg; `vnvr-ai` runs the
  `ffmpeg` beside it.
- FFmpeg is a trademark of Fabrice Bellard, originator of the FFmpeg project.

### FFmpeg libraries in the app's video player

- libavformat, libavcodec and libavutil from the same source, under the same
  licence, linked statically into `vnvr-player.exe` (Windows) and the VNVR app
  (macOS). Only the parts that read H.264 and H.265 video are built in; the
  options are in `scripts/build-ffmpeg/player.go`.
- To use your own build of these libraries: `go -C scripts/build-ffmpeg run . -player`,
  then build the app (`docs/release.md`).

### dav1d (inside `ffmpeg`)

- Licence: BSD-2-Clause. Copyright (c) VideoLAN and dav1d authors. Full text:
  `ffmpeg-LICENSE.txt`.
- The AV1 decoder, linked statically into `ffmpeg`; built unmodified from the
  source pinned in `core/third_party/dav1d.lock`.
- https://code.videolan.org/videolan/dav1d

## go2rtc (`go2rtc`, `go2rtc.exe`)

- Licence: MIT. Copyright (c) Alexey Khit.
- https://github.com/AlexxIT/go2rtc (version pinned in
  `core/third_party/go2rtc.lock`).

## Logos of AI providers

- Drawn from Simple Icons (https://simpleicons.org), CC0 1.0. The logos are
  trademarks of their owners and only show which provider is meant.

## Logos of Telegram and Zalo

- Telegram: drawn from Simple Icons (https://simpleicons.org), CC0 1.0, with
  white behind its plane.
- Zalo: "Icon of Zalo", unmodified, from Wikimedia Commons
  (https://commons.wikimedia.org/wiki/File:Icon_of_Zalo.svg), marked there as
  public domain; it comes from https://zalo.me.
- The logos are trademarks of their owners and only show which service a
  message is sent through. VNVR is not made or endorsed by Telegram or Zalo.

## ONNX Runtime (`libonnxruntime.dylib`, `onnxruntime.dll`, `libonnxruntime.so`)

- Licence: MIT. Copyright (c) Microsoft Corporation.
- https://github.com/microsoft/onnxruntime (version pinned in
  `models/manifest.json`).

## DirectML (`DirectML.dll`, Windows only)

- Microsoft Software License Terms, Microsoft DirectX Machine Learning
  (DirectML). Copyright (c) Microsoft Corporation. Not open source: it may be
  distributed in applications that run on Windows, not on its own.
- The terms and Microsoft's own third-party notices are installed next to it:
  `ai\DirectML-LICENSE.txt`, `ai\DirectML-ThirdPartyNotices.txt`.
- `vnvr-ai` works without it, on the CPU.
- https://www.nuget.org/packages/Microsoft.AI.DirectML (version pinned in
  `models/manifest.json`).

## YOLOX models (`yolox_nano.onnx`, `yolox_s_416.onnx`)

- Licence: Apache License 2.0. Copyright (c) Megvii Inc.
- `yolox_s_416.onnx` is modified by VNVR: the input of the released
  `yolox_s.onnx` is changed from 640x640 to 416x416
  (`scripts/yolox-s416`). The weights are unchanged.
- https://github.com/Megvii-BaseDetection/YOLOX (release pinned in
  `models/manifest.json`).

## dahua-p2p (compiled into `vnvr-core`)

- Licence: MIT. Copyright (c) 2022 Alexey Khit, (c) 2026 Juan Ignacio
  Donoso. See `core/third_party/dahua-p2p/LICENSE`.

## zca-js (compiled into `vnvr-core`)

- Licence: MIT. Copyright (c) 2024 - 2025 RFS-ADRENO, truong9c2208,
  JustKemForFun. Version 2.4.0.
- https://github.com/RFS-ADRENO/zca-js
- An unofficial library; not made or endorsed by Zalo. VNVR uses it for Zalo
  Chat: signing in with a QR code, listing friends and groups, sending
  messages. It is bundled with the libraries below into
  `core/internal/zca/zca.js` by `core/internal/zca/js/build.mjs`.

| Library | Licence | Copyright |
|---|---|---|
| base64-js 1.5.1 | MIT | (c) 2014 Jameson Little |
| bignumber.js 9.3.1 | MIT | (c) 2025 Michael Mclaughlin |
| buffer 6.0.3 | MIT | (c) Feross Aboukhadijeh, and other contributors |
| crypto-js 4.2.0 | MIT | (c) 2009-2013 Jeff Mott, (c) 2013-2016 Evan Vosberg |
| events 3.3.0 | MIT | Joyent, Inc. and other Node contributors |
| ieee754 1.2.1 | BSD-3-Clause | 2008 Fair Oaks Labs, Inc. |
| json-bigint 1.0.0 | MIT | (c) 2013 Andrey Sidorov |
| pako 2.2.0 | MIT and Zlib | (C) 2014-2017 Vitaly Puzrin and Andrei Tuputcyn; (C) 1995-2013 Jean-loup Gailly and Mark Adler |
| semver 7.8.6 | ISC | (c) Isaac Z. Schlueter and Contributors |
| spark-md5 3.0.2 | WTFPL or MIT, used under MIT | (C) 2015 André Cruz |
| tldts, tldts-core 6.1.86 | MIT | (c) 2017 Thomas Parisot, 2018 Rémi Berson |
| tough-cookie 5.1.2 | BSD-3-Clause | (c) 2015 Salesforce.com, Inc. |

The script runs inside `vnvr-core` in goja, with these Go modules (versions in
`core/go.mod`):

| Module | Licence | Copyright |
|---|---|---|
| github.com/dop251/goja | MIT | (c) 2016 Dmitry Panov, (c) 2012 Robert Krimen |
| goja, `ftoa` | Lucent, BSD-3-Clause | (C) 1998, 1999 Lucent Technologies; 2014 the V8 project authors |
| github.com/dop251/goja_nodejs | MIT | (c) 2016 Dmitry Panov |
| github.com/dlclark/regexp2 | MIT | (c) Doug Clark; (c) Microsoft Corporation |
| github.com/go-sourcemap/sourcemap | BSD-2-Clause | (c) 2016 The github.com/go-sourcemap/sourcemap Contributors |
| github.com/google/pprof | Apache-2.0 | Google Inc. |
| github.com/google/uuid | BSD-3-Clause | (c) 2009, 2014 Google Inc. |
| golang.org/x/text | BSD-3-Clause | 2009 The Go Authors |

## MIT License (go2rtc, ONNX Runtime, dahua-p2p, zca-js and the libraries marked MIT)

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.

## Other licences of the libraries of zca-js and goja

### BSD-3-Clause (BSD-2-Clause: the same without the third condition)

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

1. Redistributions of source code must retain the above copyright notice, this
list of conditions and the following disclaimer.

2. Redistributions in binary form must reproduce the above copyright notice,
this list of conditions and the following disclaimer in the documentation
and/or other materials provided with the distribution.

3. Neither the name of Salesforce.com nor the names of its contributors may be
used to endorse or promote products derived from this software without
specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS"
AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE
FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR
SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER
CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY,
OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.

### ISC (semver)

Permission to use, copy, modify, and/or distribute this software for any
purpose with or without fee is hereby granted, provided that the above
copyright notice and this permission notice appear in all copies.

THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES
WITH REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF
MERCHANTABILITY AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR
ANY SPECIAL, DIRECT, INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES
WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS, WHETHER IN AN
ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION, ARISING OUT OF OR
IN CONNECTION WITH THE USE OR PERFORMANCE OF THIS SOFTWARE.

### Zlib (pako)

This software is provided 'as-is', without any express or implied warranty.
In no event will the authors be held liable for any damages arising from the
use of this software.

Permission is granted to anyone to use this software for any purpose,
including commercial applications, and to alter it and redistribute it freely,
subject to the following restrictions:

1. The origin of this software must not be misrepresented; you must not claim
   that you wrote the original software. If you use this software in a
   product, an acknowledgment in the product documentation would be
   appreciated but is not required.
2. Altered source versions must be plainly marked as such, and must not be
   misrepresented as being the original software.
3. This notice may not be removed or altered from any source distribution.

### Lucent (goja, `ftoa`)

Permission to use, copy, modify, and distribute this software and
its documentation for any purpose and without fee is hereby
granted, provided that the above copyright notice appear in all
copies and that both that the copyright notice and this
permission notice and warranty disclaimer appear in supporting
documentation, and that the name of Lucent or any of its entities
not be used in advertising or publicity pertaining to
distribution of the software without specific, written prior
permission.

LUCENT DISCLAIMS ALL WARRANTIES WITH REGARD TO THIS SOFTWARE,
INCLUDING ALL IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS.
IN NO EVENT SHALL LUCENT OR ANY OF ITS ENTITIES BE LIABLE FOR ANY
SPECIAL, INDIRECT OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES
WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS, WHETHER
IN AN ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION,
ARISING OUT OF OR IN CONNECTION WITH THE USE OR PERFORMANCE OF
THIS SOFTWARE.

## Face models (`face_detection_yunet_2023mar.onnx`, `face_recognition_sface_2021dec_int8bq.onnx`)

- https://github.com/opencv/opencv_zoo (commit pinned in `models/manifest.json`)
- YuNet: MIT License, Copyright (c) 2020 Shiqi Yu
- SFace: Apache License 2.0, contributed by Yaoyao Zhong; block-quantised by
  OpenCV. The licence text is the one below.

```
MIT License

Copyright (c) 2020 Shiqi Yu <shiqi.yu@gmail.com>

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## Apache License 2.0 (YOLOX and SFace models, google/pprof)

The text is in `LICENSES/Apache-2.0.txt` in the VNVR Desktop repository and at
https://www.apache.org/licenses/LICENSE-2.0.
