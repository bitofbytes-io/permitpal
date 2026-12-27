# Grade rendered frames and save them as WebP for the app.
# Usage: plates.py city_desk mountains_phone ...  (each needs <name>_0 .. <name>_10 in work/out)
# Writes work/img/<region>-<view>-<lamps>.webp at 2x (laptop) or 3x (phone), and a 1x laptop copy ending in @1x.
import argparse
from concurrent.futures import ThreadPoolExecutor
import os
import numpy as np
from PIL import Image
from grade import S, grade, load
D=os.path.dirname(os.path.abspath(__file__))+'/work/img/';os.makedirs(D,exist_ok=True)
def one(a):
    name,n=a;region,view=name.rsplit('_',1);rgb,_=load(f'{name}_{n}');h,w=rgb.shape[:2]
    y=grade(rgb,None,h/940 if view=='desk' else 2.0*.56*1.4*h/1020)
    y=np.clip(y+np.random.default_rng(1).normal(0,.0028,y.shape[:2])[...,None],0,1)
    im=Image.fromarray((y*255+.5).astype(np.uint8));f=f'{D}{region}-{view}-{n}'
    im.save(f+'.webp',quality=82,method=6)
    if view=='desk' and h>940: im.resize((round(w*940/h),940),Image.LANCZOS).save(f+'@1x.webp',quality=84,method=6)
    return f'{os.path.basename(f)} {os.path.getsize(f+".webp")//1000} KB'
if __name__ == "__main__":
    parser = argparse.ArgumentParser(description="Export complete road scenes or a single preview.")
    parser.add_argument("scenes", nargs="+", metavar="REGION_VIEW")
    parser.add_argument("--lamp", type=int, choices=range(11), help="export only this preview frame")
    args = parser.parse_args()
    lamps = range(11) if args.lamp is None else [args.lamp]
    frames = [(scene, n) for scene in args.scenes for n in lamps]
    missing = [f"{scene}_{n}.exr" for scene, n in frames if not os.path.isfile(S + f"{scene}_{n}.exr")]
    if missing:
        parser.error("Missing rendered frames: " + ", ".join(missing))
    with ThreadPoolExecutor(4) as pool:
        for result in pool.map(one, frames):
            print(result)
