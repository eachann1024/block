#!/usr/bin/env python3
"""Rebuild the self-contained GitHub README illustrations with Python 3."""
import base64
import xml.etree.ElementTree as ET
from html import escape
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / 'docs/readme'
ICONS = ROOT / 'assets/icons'

# Light and dark variants are selected by the README's <picture>. The default
# (unanimated) geometry also serves readers who prefer reduced motion.
THEMES = {
    'light': dict(sky='#cee6fb', sea='#acd1f4', sand='#f9ecd6', shell='#dbe7f1',
                  side='#eff5fa', paper='#fff', ink='#171b21', text='#30343c',
                  muted='#626b78', subtle='#a1aab8', select='#d8e5f3', border='#cdd7e1',
                  accent='#4376cc', accentBg='#ebf3ff', shadow='#23436b',
                  hill='#a8c9df', sun='#ffcc80', deleted='#ffe7e4', red='#a13b39',
                  added='#e0f6e8', green='#196443'),
    'dark': dict(sky='#26395b', sea='#244e69', sand='#6c5b6a', shell='#2a323f',
                 side='#222832', paper='#191b20', ink='#f4f5f7', text='#e0e5ed',
                 muted='#b1bac8', subtle='#768093', select='#354051', border='#434b57',
                 accent='#8ab4ff', accentBg='#273958', shadow='#05080f',
                 hill='#485d80', sun='#ffe2ad', deleted='#45292d', red='#ffada9',
                 added='#153c32', green='#94e6be'),
}

COPY = {
    'zh': dict(title='海边周末散记', notebook='我的笔记',
               tree=['旅行', '海边周末散记', '潮汕之旅', '行李清单', '生活', '读书计划', '周末菜单', '工作'],
               start='灯塔亮起来的时候，', end='那只黑猫还坐在原地。',
               heading='周六的行程',
               tasks=['清晨，去码头看渔船出海', '午后，在街角喝一碗绿豆沙', '傍晚，沿着防波堤走到灯塔'],
               hero='写下海边的见闻，把清晨的行程拖到最前，再勾掉这一项。',
               edits='把速记存成笔记。预览 AI 精简后的句子，确认后再替换原文。',
               quick='速记', subject='海边的书店', line='门口挂着一块木牌。',
               sign='「雨停了就打烊。」', saved='已存入 海边的书店.md',
               before='那天雨下得很大，所以我们就一直待在书店里。',
               after='雨把我们留在了书店。', prompt='精简这句话',
               actions=['替换', '插入下方', '重写', '放弃']),
    'en': dict(title='Weekend by the Sea', notebook='My notes',
               tree=['Travel', 'Weekend by the Sea', 'Coastal Trip', 'Packing List', 'Home', 'Reading List', 'Sunday Lunch', 'Work'],
               start='The lighthouse came on.', end='The black cat hadn’t moved.',
               heading='Saturday',
               tasks=['Dawn · Watch the fishing boats leave the harbor', 'Noon · Stop for dessert at the corner café', 'Dusk · Walk out to the lighthouse'],
               hero='Finish a sentence, drag the dawn walk to the top of the list, then check it off.',
               edits='Save a Quick Note, then review an AI edit before replacing a sentence.',
               quick='Quick Note', subject='Seaside Books', line='A wooden sign by the door read,',
               sign='“We close when the rain stops.”', saved='Saved to Seaside Books.md',
               before='It was raining so hard that we stayed in the bookshop.',
               after='The rain kept us in the bookshop.', prompt='Make this shorter',
               actions=['Replace', 'Insert Below', 'Regenerate', 'Discard']),
}


def text(x, y, copy, size=18, weight=400, color='text', anchor='start', width=None):
    fit = f' textLength="{width}" lengthAdjust="spacingAndGlyphs"' if width else ''
    return (f'<text x="{x}" y="{y}" class="{color}" text-anchor="{anchor}" '
            f'font-size="{size}" font-weight="{weight}"{fit}>{escape(copy)}</text>')


def icon(name, x, y, size=20, color='muted'):
    return (f'<use href="#{name}" transform="translate({x-size/2:g} {y-size/2:g}) '
            f'scale({size/24:.4f})" class="{color}"/>')


def icon_defs(body):
    """Use the same layered glyphs as the desktop app, once per illustration."""
    names = sorted({el.get('href')[1:] for el in ET.fromstring(f'<g>{body}</g>').iter('use')})
    for name in names:
        layers = []
        for part, color in [('fill', 'var(--select)'), ('line', 'currentColor'),
                            ('detail', 'currentColor'), ('accent', 'var(--accent)')]:
            path = ICONS / f'{name}.{part}.svg'
            if path.exists():
                group = path.read_text().split('>', 1)[1].split('</svg>')[0]
                layers.append(group.replace('"black"', f'"{color}"'))
        if not layers:
            raise ValueError(f'Unknown icon {name}')
        yield f'<g id="{name}">' + ''.join(layers) + '</g>'


def plate(height, label, palette, body, motion):
    colors = ''.join(f'--{k}:{v};' for k, v in palette.items())
    classes = '\n'.join(f'.{k}{{fill:var(--{k});color:var(--{k})}}' for k in palette)
    return f'''<svg xmlns="http://www.w3.org/2000/svg" width="1080" height="{height}" viewBox="0 0 1080 {height}" role="img" aria-label="{escape(label)}">
<title>{escape(label)}</title>
<style>
svg{{{colors}font-family:-apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","Microsoft YaHei","Noto Sans CJK SC",Arial,sans-serif}}
{classes}
@media (prefers-reduced-motion:no-preference) {{
{motion}
}}
</style>
<defs>
  <linearGradient id="skyline" x2=".8" y2="1"><stop stop-color="{palette['sky']}"/><stop offset=".62" stop-color="{palette['sea']}"/><stop offset="1" stop-color="{palette['sand']}"/></linearGradient>
  <filter id="shadow" x="-30%" y="-40%" width="160%" height="195%"><feDropShadow dx="0" dy="9" stdDeviation="13" flood-color="{palette['shadow']}" flood-opacity=".22"/></filter>
  {''.join(icon_defs(body))}
</defs>
<rect width="1080" height="{height}" rx="25" fill="url(#skyline)"/>
{body}
</svg>
'''


# The first (dawn) item starts at the bottom. Lift it by its grip, let the
# following rows make room, drop it, then check it off. Reset under a fade.
WRITING = '''
#sentence, #agenda {animation:page 11s linear infinite}
#words {animation:type 11s linear infinite}
#caret {animation:type 11s linear infinite, blink 1s steps(1) infinite}
#pen {animation:pen 11s linear infinite}
#dawn, #noon, #dusk, #lift, #grip, #rule, #mouse, #tick {animation:11s cubic-bezier(.38,0,.18,1) infinite}
#dawn {animation-name:drag}
#noon {animation-name:down}
#dusk {animation-name:down}
#lift {animation-name:lift}
#grip {animation-name:grip}
#rule {animation-name:rule}
#mouse {animation-name:mouse}
#tick {animation-name:tick;transform-origin:349px 485px}
@keyframes page {0%,95%,100%{opacity:1} 98%,99%{opacity:0}}
@keyframes type {0%,5%{transform:translateX(-100%)} 26%,98%{transform:none} 99%,100%{transform:translateX(-100%)}}
#words, #caret {transform-box:fill-box;animation-timing-function:steps(var(--n),end),steps(1,end)}
@keyframes blink {0%,100%{opacity:1} 50%{opacity:.08}}
@keyframes pen {0%,26%{opacity:1} 29%,100%{opacity:0}}
@keyframes drag {0%,42%,100%{transform:translate(0,88px)} 46%{transform:translate(7px,84px)} 57%{transform:translate(12px,-4px)} 62%,98%{transform:none} 99%{transform:translate(0,88px)}}
@keyframes down {0%,51%,100%{transform:translateY(-44px)} 58%,98%{transform:none} 99%{transform:translateY(-44px)}}
@keyframes lift {0%,41%,65%,100%{opacity:0} 44%,60%{opacity:1}}
@keyframes grip {0%,29%,72%,100%{opacity:0} 35%,68%{opacity:1}}
@keyframes rule {0%,48%,62%,100%{opacity:0} 51%,59%{opacity:1}}
@keyframes mouse {
  0%,29%{opacity:0;transform:translate(578px,411px)}
  34%{opacity:1;transform:translate(387px,556px)}
  39%,42%{opacity:1;transform:translate(310px,573px)}
  46%{opacity:1;transform:translate(317px,569px)}
  57%{transform:translate(322px,481px)}
  62%,66%{transform:translate(310px,485px)}
  72%,74%{opacity:1;transform:translate(350px,485px)}
  75%{transform:translate(350px,485px) scale(.82)}
  77%{opacity:1;transform:translate(350px,485px)}
  86%,100%{opacity:0;transform:translate(433px,505px)}
}
@keyframes tick {0%,74%,99%,100%{transform:scale(.7);opacity:0} 76%{transform:scale(1.15);opacity:1} 78%,98%{transform:scale(1);opacity:1}}
'''


def sidebar(t):
    controls = ''.join(icon(name, 165+i*36, 73) for i, name in enumerate(['search', 'plus', 'sidebar-collapse']))
    lights = ''.join(f'<circle cx="{68+19*i}" cy="73" r="6.4" fill="{c}"/>'
                     for i, c in enumerate(['#ff6159', '#ffbd45', '#2ac840']))
    rows = []
    for i, (name, y) in enumerate(zip(t['tree'], [131, 173, 213, 253, 307, 349, 389, 443])):
        folder = i in (0, 4, 7)
        if folder:
            rows.append(icon('chevron-right' if i == 7 else 'chevron-down', 61, y, 17))
        if i == 1:
            rows.append(f'<rect x="52" y="{y-18}" width="205" height="36" rx="8" class="select"/>')
        x = 81 if folder else 92
        rows.append(icon('folder' if folder else 'note', x, y, 21, 'accent' if i == 1 else 'muted'))
        rows.append(text(x+16, y+5.5, name, 14 if not folder else 16, 600 if folder else (500 if i == 1 else 400)))
    return f'''<rect x="44" y="43" width="221" height="568" rx="14" class="side"/>
{lights}{controls}
{''.join(rows)}
<clipPath id="side-art"><rect x="44" y="476" width="221" height="135" rx="14"/></clipPath>
<g clip-path="url(#side-art)">
  <circle cx="212" cy="518" r="14" class="sun"/>
  <path d="M44 529Q70 513 106 525T183 527T265 519V612H44Z" class="hill" opacity=".46"/>
  <path d="M44 532Q85 548 144 533T265 538V612H44Z" class="hill" opacity=".43"/>
  <path d="M45 544Q81 536 136 546T265 544V612H44Z" class="side" opacity=".46"/>
  <path d="M160 512q4 -2 7 2q3 -5 7 -4m5 -7q3 -2 5 1q3 -4 5 -3" fill="none" stroke="var(--muted)" stroke-width="1.5" stroke-linecap="round" opacity=".76"/>
</g>
{icon('folder-open', 72, 583, 22)}{text(92, 589, t['notebook'], 15, 600)}{icon('sliders', 235, 583)}'''


def writing(lang, t, palette):
    coast = base64.b64encode((OUT / 'coast.jpg').read_bytes()).decode()
    controls = ''.join(icon(name, x, 74, 22, 'subtle' if name == 'arrow-right' else 'muted') for x, name in
                       [(303,'arrow-left'), (340,'arrow-right'), (910,'message-square'), (949,'sparkles'), (988,'more')])
    prefix, width, space = (162, 180, 0) if lang == 'zh' else (202, 241, 6)
    start = 340 + prefix + space
    items = []
    for i, task in enumerate(t['tasks']):
        y = 485+i*44
        items.append(f'<rect x="339" y="{y-10}" width="20" height="20" rx="5" fill="none" stroke="var(--subtle)" stroke-width="1.8"/>' + text(373, y+6, task))
    body = f'''<rect x="35" y="34" width="1010" height="586" rx="21" class="shell" filter="url(#shadow)"/>
{sidebar(t)}
<rect x="274" y="43" width="762" height="568" rx="14" class="paper"/>
{controls}{text(655, 79, t['title'], 15, 500, 'muted', 'middle')}
{text(340, 151, t['title'], 35, 700, 'ink')}
<clipPath id="cover"><rect x="340" y="174" width="630" height="156" rx="9"/></clipPath>
<image x="340" y="174" width="630" height="156" clip-path="url(#cover)" preserveAspectRatio="xMidYMid slice" href="data:image/jpeg;base64,{coast}"/>
<g id="sentence" style="--n:{len(t['end'])}">
  {text(340, 371, t['start'], width=prefix)}
  <clipPath id="reveal"><rect id="words" x="{start}" y="346" width="{width}" height="36"/></clipPath>
  <g clip-path="url(#reveal)">{text(start, 371, t['end'], width=width)}</g>
  <g id="pen"><g id="caret"><rect x="{start+3}" y="350" width="{width}" height="26" fill="none"/><rect x="{start+width+1}" y="351" width="2.2" height="25" class="accent"/></g></g>
</g>
{text(340, 438, t['heading'], 25, 650, 'ink')}
<g id="agenda">
  <g id="dusk">{items[2]}</g>
  <g id="noon">{items[1]}</g>
  <path id="rule" d="M337 461H969" stroke="var(--accent)" stroke-width="2.6" opacity="0"/>
  <g id="dawn">
    <rect id="lift" x="329" y="464" width="632" height="42" rx="7" class="accentBg" stroke="var(--accent)" opacity="0"/>
    <g id="grip">{icon('drag', 310, 485, 24, 'accent')}</g>
    {items[0]}
    <g id="tick"><rect x="338" y="474" width="22" height="22" rx="5" class="accent"/><path d="M343 485l4 4 8-9" fill="none" stroke="var(--paper)" stroke-width="2.5" stroke-linejoin="round" stroke-linecap="round"/></g>
  </g>
</g>
<path id="mouse" opacity="0" d="M0 0V24L6 18L11 28L17 25L12 15H21Z" fill="#181b22" stroke="#fff" stroke-width="2" stroke-linejoin="round"/>'''
    return plate(660, t['hero'], palette, body, WRITING)


EDITING = '''
#notice, #store, #review, #accept, #result {animation:9s ease-in-out infinite}
#notice {animation-name:saved}
#store {animation-name:store;transform-origin:427px 72px}
#review {animation-name:review}
#accept {animation-name:accept;transform-origin:585px 259px}
#result {animation-name:result}
@keyframes store {0%,13%,18%,100%{transform:none} 16%{transform:scale(.7)}}
@keyframes saved {0%,16%,92%,100%{opacity:0;transform:translateY(6px)} 21%,85%{opacity:1;transform:none}}
@keyframes review {0%,65%,100%{opacity:1;transform:none} 69%,92%{opacity:0;transform:translateY(-4px)}}
@keyframes accept {0%,59%,65%,100%{transform:none} 62%{transform:scale(.92)}}
@keyframes result {0%,67%,94%,100%{opacity:0} 71%,90%{opacity:1}}
'''


def editing(t, palette):
    slots = ''.join(text(199+i*32, 78, str(i+1), 15, 600, 'accent' if not i else 'muted', 'middle') for i in range(5))
    actions = ''.join(text(x, 264, label, 15, 500, 'paper' if not i else 'muted', 'middle')
                      for i, (x, label) in enumerate(zip([585, 704, 829, 973], t['actions'])))
    body = f'''<g filter="url(#shadow)" class="paper">
  <rect x="38" y="38" width="460" height="274" rx="15"/>
  <rect x="520" y="38" width="522" height="274" rx="15"/>
</g>
{text(65, 78, t['quick'], 16, 500, 'muted')}
<rect x="185" y="59" width="28" height="28" rx="7" class="accentBg"/>{slots}
<g id="store">{icon('tray-in', 427, 72, 23, 'accent')}</g>{icon('close', 465, 72)}
{text(66, 142, t['subject'], 26, 650, 'ink')}
{text(66, 184, t['line'])}{text(66, 216, t['sign'])}
<g id="notice"><circle cx="78" cy="272" r="4.5" class="green"/>{text(92, 277, t['saved'], 15, 500, 'muted')}</g>
{icon('sparkles', 562, 74, 25, 'accent')}{text(584, 80, t['prompt'], 17, 600)}
<g id="review">
  <rect x="547" y="113" width="468" height="103" rx="8" fill="none" stroke="var(--subtle)" stroke-width="1.4" stroke-dasharray="5 5"/>
  <rect x="558" y="124" width="446" height="36" rx="4" class="deleted"/>
  <g text-decoration="line-through" class="red">{text(570, 148, t['before'], 16.2, 400, 'red')}</g>
  <rect x="558" y="169" width="446" height="36" rx="4" class="added"/>
  {text(570, 193, t['after'], 16.2, 500, 'green')}
  <rect id="accept" x="538" y="239" width="94" height="39" rx="19.5" class="ink"/>
  {actions}
</g>
<g id="result" opacity="0">{text(559, 153, t['after'], 20, 500, 'ink')}</g>'''
    return plate(350, t['edits'], palette, body, EDITING)


# The three download links share a row, even when GitHub narrows the article.
# Keep the outer SVG without a viewBox so its viewport follows the image width.
DOWNLOADS = {
    'macos': ('macOS', 'Apple Silicon', '''<path d="M16.8.5c.2 2.9-2.1 5.5-4.9 5.5-.2-2.6 2-5.2 4.9-5.5ZM20.8 8.4c-3.8 2.3-3.5 7.7.7 9.3-1.2 3.2-3.3 5.9-5.3 5.9-1.5 0-2.3-1-4.1-1s-2.8 1-4.1 1c-2.5 0-6.1-5.9-6.1-10.6 0-4.1 2.7-6.8 6.1-6.8 1.7 0 3 1.1 4.1 1.1s2.9-1.2 4.6-1.2c1.8 0 3.2.8 4.1 2.3Z"/>'''),
    'windows': ('Windows', 'EXE · x64', '''<path d="M1.5 1.5h10v10h-10zm11 0h10v10h-10zm-11 11h10v10h-10zm11 0h10v10h-10z"/>'''),
    'linux': ('Linux', 'AppImage · x64', '''<path d="M11.7.4c-3.9 0-5 2.8-5 6.4 0 1.4-.8 2.6-1.7 4-1.3 2-2.4 4-1.9 6.4-1.4.3-1 1.7-1.8 3.3-.6 1.2.1 1.7 2 1.9 2 .2 4.9 2.5 6 .3q2.7-.6 5.4 0c1.7 2.1 3.2.3 5.4-.8 1.6-.8 4-1 2.4-3-.6-.7-.8-2.3-1.8-2.6.5-2.5-.7-4.6-2.2-6.7-1.1-1.6-1.4-2.4-1.4-4.4C17.1 2.4 15.1.4 11.7.4Z"/>
  <g fill="var(--side)"><ellipse cx="9.6" cy="6" rx="1.5" ry="2.1"/><ellipse cx="14" cy="5.9" rx="1.8" ry="2.2"/>
    <path d="M8.8 8q3.1-2.5 6.4-.2l-3.4 1.8ZM8.5 9.1l3.2 1.7 3.6-1.9c.9 2.5 3 5 2 7.4-2.2.4-1.7 2.3-2.8 3.8-1.4.7-3.5.9-5.2.1-.2-1.5-2.2-3.4-3.2-4.1-.5-2 1.6-5.1 2.4-7Z"/>
  </g><ellipse cx="10" cy="6.3" rx=".7" ry="1.2"/><ellipse cx="13.7" cy="6.1" rx=".8" ry="1.2"/>'''),
}


def download_button(platform, package, mark):
    def colors(scheme):
        return ''.join(f'--{k}:{THEMES[scheme][k]};' for k in ('side', 'border', 'ink', 'muted', 'accent', 'select'))

    arrow = icon('download', 0, 0, 24, 'arrow')
    return f'''<svg xmlns="http://www.w3.org/2000/svg" width="100%" height="88" role="img" aria-label="{platform}, {package}">
<title>{platform} · {package}</title>
<style>
svg{{{colors('light')}font-family:system-ui,-apple-system,"Segoe UI",sans-serif;fill:var(--ink)}}
@media (prefers-color-scheme:dark){{svg{{{colors('dark')}}}}}
.mark{{transform:translate(15%,44px) scale(1.3) translate(-12px,-12px)}}
.label{{transform:translate(29%,0);font-size:18px;font-weight:650}}
.package{{font-size:13px;font-weight:450;fill:var(--muted)}}
.action{{transform:translate(86%,44px);color:var(--accent)}}
@media (max-width:216px){{
  .mark{{transform:translate(50%,21px) translate(-12px,-12px)}}
  .label{{transform:translate(50%,14px);text-anchor:middle;font-size:min(15px,16vw)}}
  .package{{font-size:min(12px,11vw)}}
  .action{{transform:translate(83%,21px) scale(.67)}}
}}
</style>
<defs>{''.join(icon_defs(arrow))}</defs>
<rect x="1%" y="3.5" width="98%" height="81" rx="13" fill="var(--side)" stroke="var(--border)"/>
<g class="mark">{mark}</g>
<g class="label"><text y="40">{platform}</text><text y="60" class="package">{package}</text></g>
<g class="action">{arrow}</g>
</svg>
'''


def main():
    for name, spec in DOWNLOADS.items():
        svg = download_button(*spec)
        ET.fromstring(svg)
        (OUT / f'download-{name}.svg').write_text(svg, encoding='utf-8')

    for lang, copy in COPY.items():
        for scheme, palette in THEMES.items():
            out = (OUT if lang == 'zh' else OUT / lang) / scheme
            out.mkdir(parents=True, exist_ok=True)
            for name, svg in [('hero', writing(lang, copy, palette)), ('features', editing(copy, palette))]:
                ET.fromstring(svg)
                (out / f'{name}.svg').write_text(svg, encoding='utf-8')


if __name__ == '__main__':
    main()
