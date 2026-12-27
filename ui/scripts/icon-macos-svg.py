"""Write the master icon on the macOS icon grid: an 824 px tile with its corners already rounded,
100 px clear around it. icon.icns is rendered from this. macOS before 26, and any version when the
icon is set at run time (tauri dev), draws it exactly as it is, so a full-bleed square shows square."""
import sys
src, dst = sys.argv[1], sys.argv[2]
svg = open(src, encoding='utf-8').read()
inner = svg[svg.index('<defs>'):svg.rindex('</svg>')]
open(dst, 'w', encoding='utf-8').write(
    '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1024 1024" fill="none">'
    '<clipPath id="vnvr-mac-tile"><rect x="100" y="100" width="824" height="824" rx="185.4"/></clipPath>'
    '<g clip-path="url(#vnvr-mac-tile)"><g transform="translate(100 100) scale(0.8046875)">'
    f'{inner}</g></g></svg>\n')
