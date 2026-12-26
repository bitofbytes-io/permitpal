# Shaded relief of North Carolina from real elevation tiles, framed to match the mockup's map projection
import os,sys,json,math,re,numpy as np
from PIL import Image,ImageDraw,ImageFilter
S=os.path.dirname(os.path.abspath(__file__))
Z=9;x0,x1,y0,y1=134,150,198,208
M=np.zeros(((y1-y0+1)*256,(x1-x0+1)*256),np.float32)
for x in range(x0,x1+1):
    for y in range(y0,y1+1):
        a=np.asarray(Image.open(f'{S}/work/tiles/9_{x}_{y}.png').convert('RGB'),dtype=np.float32);M[(y-y0)*256:(y-y0+1)*256,(x-x0)*256:(x-x0+1)*256]=a[...,0]*256+a[...,1]+a[...,2]/256-32768
K=math.cos(math.radians(35.3));s=1290/((-75.45+84.33)*K)
VB=(50,108,1370,564);R=1.4;W,H=int(VB[2]*R),int(VB[3]*R)
X=VB[0]+(np.arange(W)+.5)/R;Y=VB[1]+(np.arange(H)+.5)/R
lon=(X-92)/(K*s)-84.33;lat=36.6-(Y-150)/s
n=256*2**Z;px=(lon+180)/360*n-x0*256;py=(1-np.log(np.tan(np.radians(lat))+1/np.cos(np.radians(lat)))/math.pi)/2*n-y0*256
px=np.clip(px,0,M.shape[1]-2);py=np.clip(py,0,M.shape[0]-2);ix,iy=px.astype(int),py.astype(int);fx,fy=(px-ix)[None],(py-iy)[:,None]
E=(M[iy][:,ix]*(1-fx)+M[iy][:,ix+1]*fx)*(1-fy)+(M[iy+1][:,ix]*(1-fx)+M[iy+1][:,ix+1]*fx)*fy
g=json.load(open(S+'/nc-outline.json'))
SS=2;im=Image.new('L',(W*SS,H*SS),0);dr=ImageDraw.Draw(im)
for sub in re.split(r'(?=M)',g['nc']):
    q=[float(v) for v in re.findall(r'-?\d+\.?\d*',sub)]
    if len(q)>=6: dr.polygon([((a-VB[0])*R*SS,(b-VB[1])*R*SS) for a,b in zip(q[::2],q[1::2])],fill=255)
def gblur(a,r):
    k=np.exp(-.5*(np.arange(-int(3*r),int(3*r)+1)/r)**2);k/=k.sum();p=len(k)//2
    f=lambda b:np.apply_along_axis(lambda v:np.convolve(np.pad(v,p,'edge'),k,'valid'),1,b);return f(f(a).T).T
mask=np.asarray(im.resize((W,H),Image.LANCZOS),np.float32)/255
land=E>.4
from PIL import ImageFilter as IF
big=np.asarray(Image.fromarray((mask*255).astype(np.uint8)).resize((W//4,H//4)).filter(IF.MaxFilter(15)).filter(IF.MinFilter(3)).resize((W,H),Image.BILINEAR),np.float32)/255>.5
LO,LA=np.meshgrid(lon,lat);coast=(LO>-78.52)&(LA<36.548)&~((LO<-78.0)&(mask<.5)&(LA>33.86)&(LO<-78.54))
from_sc=(LA<33.853+(LO+78.541)*-.05)&(LO<-78.541)
soft=np.clip((gblur(E,1.1)-.1)/.7,0,1);cz_=np.clip((LO+78.9)/.35,0,1);m2=np.where(coast&big,soft,0)*(LO>-78.5);mask=np.where(LO>-78.3,m2,mask).astype(np.float32)
El=np.maximum(E,0);km=111.0*1/(s*R)  # km per px
ex=9.0;hh=(np.sqrt(El/2000)*.55+El/2000*.45)*2.0*ex/km   # compress so the Piedmont still shows form
def shade(h,az,alt):
    gy,gx=np.gradient(h);nrm=np.sqrt(gx*gx+gy*gy+1);a,b=math.radians(az),math.radians(alt)
    return np.clip((-gx*math.sin(a)*math.cos(b)+gy*math.cos(a)*math.cos(b)+math.sin(b))/nrm,0,1)
sh=.62*shade(hh,315,38)+.23*shade(gblur(hh,2.5),290,45)+.15*shade(hh,20,55)
ao=np.clip((hh-gblur(hh,14))/60,-1,1);sh=np.clip(sh*(1+.55*ao),0,1.3)
lo,hi=np.percentile(sh[mask>.5],[1,99.6]);t=np.clip((sh-lo)/(hi-lo),0,1.08)
c=lambda *v:np.array(v,np.float32)/255
def rp(t,st):
    o=np.zeros(t.shape+(3,),np.float32)
    for i in range(3): o[...,i]=np.interp(t,[p for p,_ in st],[q[i] for _,q in st])
    return o
el=np.clip(El/1500,0,1)[...,None]
col=rp(t,[(0,c(8,13,24)),(.35,c(20,31,51)),(.62,c(36,52,80)),(.85,c(78,99,135)),(1.08,c(168,188,220))]);warm=rp(t,[(0,c(12,12,22)),(.35,c(36,38,58)),(.62,c(66,70,98)),(.85,c(128,126,150)),(1.08,c(232,212,206))]);col=col*(1-el*.75)+warm*el*.75
sea=np.clip(gblur((~land).astype(np.float32),1.0),0,1)[...,None];dp=np.clip(-E/40,0,1)[...,None];water=c(7,18,34)*(1-dp)+c(4,9,18)*dp;col=col*(1-sea)+water*sea
m=mask[...,None];glow=gblur(mask,9)[...,None];shadow=np.roll(np.roll(gblur(mask,7),10,0),4,1)[...,None]
outc=(col*.20+c(5,8,15)*.80)*(1-.55*shadow*(1-m));res=outc*(1-m)+col*m
edge=np.clip(gblur(mask,.9)-gblur(mask,2.2),0,1)[...,None];res=np.clip(res+edge*m*c(140,170,220)*1.5,0,1)
# feather to nothing at the frame so the map sits on the glass
fx_=np.minimum(np.arange(W),np.arange(W)[::-1])/(150*R);fy_=np.minimum(np.arange(H),np.arange(H)[::-1])/(90*R);f=np.clip(np.minimum(fx_[None],fy_[:,None]),0,1);f=(f*f*(3-2*f))[...,None];al=np.clip(np.maximum(f*.9,m),0,1)
Image.fromarray((np.clip(np.concatenate([res,al],-1),0,1)*255+.5).astype(np.uint8),'RGBA').save(S+'/work/img/relief.webp',quality=88,method=6);print(W,H,float(El.max()))
