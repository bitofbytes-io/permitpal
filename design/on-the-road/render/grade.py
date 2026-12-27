# EXR -> graded image: haze by depth, bloom, filmic curve, slight grain
import os,sys,numpy as np
from PIL import Image
S=os.path.dirname(os.path.abspath(__file__))+'/work/out/'
def load(n):
    import OpenEXR
    ch={}
    with OpenEXR.File(S+n+'.exr',separate_channels=True) as f:
        for p in f.parts:
            for k,c in p.channels.items(): ch[(p.name() or '')+'|'+k]=np.asarray(c.pixels,dtype=np.float32)
    pick=lambda q:[v for k,v in ch.items() if q(k)][0]
    rgb=np.stack([pick(lambda k:'ombined' in k and k.endswith('.'+x)) for x in 'RGB'],-1);z=pick(lambda k:'epth' in k or k.endswith('.Z'))
    return rgb,z
def blur(a,r):
    n=max(1,int(r));k=np.exp(-.5*(np.arange(-3*n,3*n+1)/r)**2);k/=k.sum()
    h,w,_=a.shape;N=w+len(k);A=np.fft.irfft(np.fft.rfft(np.pad(a,((0,0),(3*n,3*n),(0,0)),'edge'),n=N+len(k)+6*n,axis=1)*np.fft.rfft(k,n=N+len(k)+6*n)[None,:,None],axis=1)[:,6*n:6*n+w]
    N=h+len(k);return np.fft.irfft(np.fft.rfft(np.pad(A,((3*n,3*n),(0,0),(0,0)),'edge'),n=N+len(k)+6*n,axis=0)*np.fft.rfft(k,n=N+len(k)+6*n)[:,None,None],axis=0)[6*n:6*n+h].astype(np.float32)
def grade(rgb,z,sc,exp=1.14):
    a=rgb
    hot=np.clip(a-1.1,0,14);b=sum(w*blur(hot,r*sc) for r,w in ((1.6,.18),(6,.10),(20,.050),(64,.022)));a=a+b
    a=a*exp
    A,B,C,D_,E=2.51,.03,2.43,.59,.14;x=a*.80;y=np.clip(x*(A*x+B)/(x*(C*x+D_)+E),0,1)
    y=y**(1/2.2)
    l=y@np.array([.2126,.7152,.0722],np.float32);y=l[...,None]+(y-l[...,None])*1.06
    return np.clip(y,0,1)
def save(y,p,q=86,grain=.0028):
    g=np.random.default_rng(1).normal(0,grain,y.shape[:2])[...,None];im=Image.fromarray((np.clip(y+g,0,1)*255+.5).astype(np.uint8));im.save(p,quality=q,optimize=True,progressive=True,subsampling=0) if p.endswith('jpg') else im.save(p);return im
if __name__=='__main__':
    for n in sys.argv[1:]:
        a,z=load(n);print(n,a.shape,float(a.mean()));save(grade(a,z,a.shape[1]/1440),S+n+'.png')
