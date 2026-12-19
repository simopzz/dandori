import subprocess,pathlib,tempfile
S=pathlib.Path(__file__).parent
INK,OR,W,G='#111111','#ff4f1f','#ffffff','#ececec'
def grid(c,step=40): return f'<path stroke="{c}" d="'+''.join(f'M{x+.5} 0V320' for x in range(0,1280,step))+''.join(f'M0 {y+.5}H1280' for y in range(0,320,step))+'"/>'
def r(x,y,w,h,c): return f'<rect x="{x}" y="{y}" width="{w}" height="{h}" fill="{c}"/>'
def t(x,y,s,txt,c,f='L',a='start',ls='0'): 
    return f'<text x="{x}" y="{y}" font-size="{s}" fill="{c}" text-anchor="{a}" letter-spacing="{ls}" class="{f}">{txt}</text>'
v={}
# A: preparations end to end, all meeting the orange now line
a=r(0,0,1280,320,W)+grid(G)
a+=t(34,158,136,'段取り',INK,'J')+t(40,262,88,'Dandori',INK,ls='-3')
for x,y,w in[(560,40,200),(640,80,280),(800,120,240),(880,160,200),(960,200,120)]: a+=r(x,y,w,38,INK)
a+=r(1080,40,160,200,OR)+r(520,279,760,2,INK)+r(1077,0,6,320,OR)
v['a-steps']=a

name=lambda c:t(34,158,136,'段取り',c,'J')+t(40,262,88,'Dandori',c,ls='-3')
# A2: square block, same composition
a=r(0,0,1280,320,W)+grid(G)+name(INK)
for x,y,w in[(520,40,200),(600,80,280),(760,120,240),(840,160,200),(920,200,120)]: a+=r(x,y,w,38,INK)
a+=r(1040,40,200,200,OR)+r(480,279,800,2,INK)+r(1037,0,6,320,OR)
v['a2']=a
# A3: full height, the square bleeds off three edges
def stairs(c): return ''.join(r(x,y,w,38 if y<280 else 40,c) for x,y,w in[(480,0,160),(520,40,200),(600,80,200),(640,120,240),(720,160,200),(760,200,200),(840,240,120),(880,280,80)])
v['a3']=r(0,0,1280,320,W)+grid(G)+name(INK)+stairs(INK)+r(960,0,320,320,OR)
# A4: the same on ink
v['a4']=r(0,0,1280,320,INK)+grid('#242424')+name(W)+stairs(W)+r(960,0,320,320,OR)
# A5: squares that double up to the orange one
v['a5']=r(0,0,1280,320,W)+grid(G)+name(INK)+r(640,280,40,40,INK)+r(680,240,80,80,INK)+r(760,120,200,200,INK)+r(960,0,320,320,OR)
css='@font-face{font-family:H;src:url(../../internal/web/static/fonts/hanken-grotesk-latin.woff2);font-weight:100 900}@font-face{font-family:Z;src:url(../../internal/web/static/fonts/zen-kaku-gothic-new-ja-700.woff2);font-weight:700}body{margin:0}svg{display:block}.L{font-family:H;font-weight:800}.J{font-family:Z;font-weight:700}'
svgs=[f'<svg width="1280" height="320" viewBox="0 0 1280 320">{x}</svg>' for x in v.values()]
(S/'variants.html').write_text('<meta charset=utf8><style>'+css+'body{background:#777;display:grid;gap:20px}</style>'+''.join(svgs))
subprocess.run(['chromium','--headless','--allow-file-access-from-files','--hide-scrollbars','--virtual-time-budget=2000',f'--user-data-dir={tempfile.mkdtemp()}','--window-size=1280,1680',f'--screenshot={S}/variants.png',f'file://{S}/variants.html'],stderr=subprocess.DEVNULL)

(S/'a2.html').write_text('<meta charset=utf8><style>'+css+'</style>'+svgs[1])
subprocess.run(['chromium','--headless','--allow-file-access-from-files','--hide-scrollbars','--virtual-time-budget=2000','--force-device-scale-factor=2',f'--user-data-dir={tempfile.mkdtemp()}','--window-size=1280,320',f'--screenshot={S}/a2.png',f'file://{S}/a2.html'],stderr=subprocess.DEVNULL)
