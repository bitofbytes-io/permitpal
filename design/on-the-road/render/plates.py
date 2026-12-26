# Grade rendered frames and save them as WebP for the app.
# Usage: plates.py city_desk mountains_phone ...  (each needs <name>_0 .. <name>_10 in work/out)
# Writes work/img/<region>-<view>-<lamps>.webp at 2x (laptop) or 3x (phone), and a 1x laptop copy ending in @1x.
import sys,os;sys.path.insert(0,os.path.dirname(os.path.abspath(__file__)))
from concurrent.futures import ThreadPoolExecutor
from grade import *
D=os.path.dirname(os.path.abspath(__file__))+'/work/img/';os.makedirs(D,exist_ok=True)
def one(a):
    name,n=a;region,view=name.rsplit('_',1);rgb,_=load(f'{name}_{n}');h,w=rgb.shape[:2]
    y=grade(rgb,None,h/940 if view=='desk' else 2.0*.56*1.4*h/1020)
    y=np.clip(y+np.random.default_rng(1).normal(0,.0028,y.shape[:2])[...,None],0,1)
    im=Image.fromarray((y*255+.5).astype(np.uint8));f=f'{D}{region}-{view}-{n}'
    im.save(f+'.webp',quality=82,method=6)
    if view=='desk' and h>940: im.resize((round(w*940/h),940),Image.LANCZOS).save(f+'@1x.webp',quality=84,method=6)
    return f'{os.path.basename(f)} {os.path.getsize(f+".webp")//1000} KB'
with ThreadPoolExecutor(4) as t:
    for r in t.map(one,[(a,n) for a in sys.argv[1:] for n in range(11) if os.path.exists(S+f'{a}_{n}.exr')]): print(r)
