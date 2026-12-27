import os,numpy as np;from PIL import Image
D=os.path.dirname(os.path.abspath(__file__))+'/work/img/'
L=lambda c:(lambda v:v@np.array([.2126,.7152,.0722]))(np.where(c<=.04045,c/12.92,((c+.055)/1.055)**2.4))
def chk(f,s,box,fg,n,scrim=None):
    a=np.asarray(Image.open(D+f).convert('RGB'),float)/255;x0,y0,x1,y1=[int(v*s) for v in box];a=a[y0:y1,x0:x1]
    if scrim:
        cx,cy,rx,ry,al,ex=scrim;yy,xx=np.mgrid[y0:y1,x0:x1]/s;r=np.sqrt(((xx-cx)/rx)**2+((yy-cy)/ry)**2)/ex;k=(np.clip(1-r,0,1)*al)[...,None];a=a*(1-k)+np.array([6,12,34])/255*k
    l=L(a);f_=L(np.array(fg)/255);c=(f_+.05)/(l+.05);print(f'{n:22s} worst {np.percentile(c,1):.2f}  median {np.median(c):.2f}')
w=(238,243,251);s_=(244,250,246)
# Usage: contrast.py [pad]   Checks every <region>-desk-<n>.webp and <region>-phone-<n>.webp in work/img.
import sys,glob
pad=int(sys.argv[1]) if len(sys.argv)>1 else 0
SC=(62,148,558,182,.62,.7*1.414)
def desk(f):
    s=Image.open(D+f).height/940;p=lambda x0,y0,x1,y1:(x0+pad,y0,x1+pad,y1);sc=(SC[0]+pad,*SC[1:])
    print(f);chk(f,s,p(48,95,480,240),w,'  headline',sc);chk(f,s,p(1028,165,1365,290),s_,'  sign');chk(f,s,p(1086,125,1150,150),s_,'  sign east');chk(f,s,p(585,30,1392,58),w,'  nav');chk(f,s,p(56,820,360,842),(179,192,214),'  note on glass')
def phone(f):
    s=Image.open(D+f).height/340;print(f);chk(f,s,(20,24,230,104),w,'  headline');chk(f,s,(196,108,364,174),s_,'  sign')
for f in sorted(glob.glob(D+'*-desk-*.webp')):
    if '@' not in f: desk(os.path.basename(f))
for f in sorted(glob.glob(D+'*-phone-*.webp')): phone(os.path.basename(f))
