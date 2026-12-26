# Road-at-dusk scene. Args: key=value ...
import bpy,math,random,sys,os
import numpy as np
A=dict(a.split('=',1) for a in sys.argv[1:])
view=A.get('view','desk');region=A.get('region','city');lit=int(A.get('lit',6));posts=int(A.get('posts',22))
scale=float(A.get('scale',.5));spp=int(A.get('spp',64));out=A['out'];border=A.get('border')
OUT=os.path.dirname(os.path.abspath(__file__))+'/work/out/';os.makedirs(OUT,exist_ok=True)
random.seed(7);rng=np.random.default_rng(7)
bpy.ops.wm.read_factory_settings(use_empty=True)
sc=bpy.context.scene;D=bpy.data
# px layout of each view: size, vanishing point, focal px, sign rect (x,y,w,h) or None
V={'desk':(1440,940,740,356,1000,(1000,96,392,222)),'phone':(390,340,172,250,560,(184,98,192,84)),'strip':(333,222,146,134,540,None)}[view]
W,Hh,VX,VY,F,SIGN=V
# pad=N adds N px of view on both sides of the laptop frame. Layout coordinates stay 0..1440.
PAD=int(A.get('pad',0));WIDE=W+2*PAD
EYE=1.28
ss_=lambda t:(lambda t:t*t*(3-2*t))(min(max(t,0),1))
def cx(y):
    if region=='mountains': return 30*ss_(y/210)-46*ss_((y-170)/260)
    if region=='coast': return -5*ss_(y/300)+30*ss_((y-240)/600)
    return 15*ss_(y/270)
def cz(y):
    if region=='coast': return 11*ss_((y-170)/330)*(1-ss_((y-620)/300))
    if region=='mountains': return -1.6*math.sin(math.pi*min(1,max(0,y)/170))**2+9*ss_((y-120)/300)
    t=min(max(y/330,0),1);d=-2.6*math.sin(math.pi*min(1,y/300))**2 if y>0 else 0
    return d+(1.2*t*t if y>0 else 0)
def node(nt,t,**k):
    n=nt.nodes.new(t)
    for a,b in k.items():
        if a in n.inputs: n.inputs[a].default_value=b
        else: setattr(n,a,b)
    return n
def mat(name,col=(.5,.5,.5),rough=.6,metal=0,emit=None,es=0,coat=0,spec=.5,trans=0):
    m=D.materials.new(name);m.use_nodes=True;b=m.node_tree.nodes['Principled BSDF'];i=b.inputs
    i['Base Color'].default_value=(*col,1);i['Roughness'].default_value=rough;i['Metallic'].default_value=metal
    i['Specular IOR Level'].default_value=spec;i['Coat Weight'].default_value=coat;i['Coat Roughness'].default_value=.04
    if emit: i['Emission Color'].default_value=(*emit,1);i['Emission Strength'].default_value=es
    if trans: i['Subsurface Weight'].default_value=trans
    return m
def obj(name,v,f,m=None,uv=None,smooth=False,mats=None,fm=None):
    me=D.meshes.new(name);me.from_pydata([tuple(map(float,p)) for p in v],[],[tuple(map(int,q)) for q in f]);me.update()
    if m: me.materials.append(m)
    for x in mats or []: me.materials.append(x)
    if fm is not None: me.polygons.foreach_set('material_index',np.asarray(fm,dtype=np.int32))
    if smooth: me.polygons.foreach_set('use_smooth',np.ones(len(me.polygons),dtype=bool))
    if uv is not None:
        l=me.uv_layers.new(name='UVMap');idx=np.empty(len(me.loops),dtype=np.int32);me.loops.foreach_get('vertex_index',idx)
        l.data.foreach_set('uv',np.asarray(uv,dtype=np.float32)[idx].ravel())
    o=D.objects.new(name,me);sc.collection.objects.link(o);return o
def tube(path,rad,n=10,cap=True):
    v=[];f=[];P=[np.array(p,float) for p in path]
    for i,p in enumerate(P):
        d=P[min(i+1,len(P)-1)]-P[max(i-1,0)];d/=np.linalg.norm(d)+1e-9;u=np.cross(d,[0,1,0] if abs(d[1])<.9 else [1,0,0]);u/=np.linalg.norm(u);w=np.cross(d,u)
        r=rad[i] if hasattr(rad,'__len__') else rad
        for k in range(n): a=2*math.pi*k/n;v.append(p+r*(math.cos(a)*u+math.sin(a)*w))
    for i in range(len(P)-1):
        for k in range(n): a=i*n+k;b=i*n+(k+1)%n;f.append((a,b,b+n,a+n))
    if cap: f+=[tuple(range(n))[::-1],tuple(range((len(P)-1)*n,len(P)*n))]
    return v,f
def join(parts):
    v=[];f=[];m=[]
    for i,(a,b) in enumerate(parts):
        o=len(v);v+=list(a);f+=[tuple(o+k for k in q) for q in b];m+=[i]*len(b)
    return v,f,m
def boxm(x0,x1,y0,y1,z0,z1):
    v=[(x,y,z) for z in (z0,z1) for y in (y0,y1) for x in (x0,x1)]
    return v,[(0,2,3,1),(4,5,7,6),(0,1,5,4),(2,6,7,3),(0,4,6,2),(1,3,7,5)]
def rot(v,yaw,off):
    c,s=math.cos(yaw),math.sin(yaw);return [(p[0]*c-p[1]*s+off[0],p[0]*s+p[1]*c+off[1],p[2]+off[2]) for p in v]
# ---------- sky
w=D.worlds.new('w');sc.world=w;w.use_nodes=True;nt=w.node_tree;L=nt.links;bg=nt.nodes['Background']
tc=node(nt,'ShaderNodeTexCoord');sep=node(nt,'ShaderNodeSeparateXYZ');L.new(tc.outputs['Generated'],sep.inputs[0])
def math_(op,a,b=None,c=None,clamp=False):
    n=node(nt,'ShaderNodeMath',operation=op,use_clamp=clamp)
    for i,x in enumerate((a,b,c)):
        if x is None: continue
        if isinstance(x,(int,float)): n.inputs[i].default_value=x
        else: L.new(x,n.inputs[i])
    return n.outputs[0]
def ramp(fac,stops,nt=nt,L=L,mode='EASE'):
    r=nt.nodes.new('ShaderNodeValToRGB');e=r.color_ramp.elements;r.color_ramp.interpolation=mode
    while len(e)<len(stops): e.new(.5)
    for q,(p,c) in zip(e,stops): q.position=p;q.color=(*c,1)
    L.new(fac,r.inputs[0]);return r.outputs[0]
def mixc(f,a,b,mode='MIX',nt=nt,L=L):
    n=nt.nodes.new('ShaderNodeMix');n.data_type='RGBA';n.blend_type=mode
    for s,x in (('Factor',f),('A',a),('B',b)):
        k=[q for q in n.inputs if q.name==s and q.enabled][0]
        if isinstance(x,(int,float)): k.default_value=x
        elif isinstance(x,tuple): k.default_value=(*x,1)
        else: L.new(x,k)
    return [q for q in n.outputs if q.enabled][0]
z=math_('MAXIMUM',sep.outputs[2],0.0);X=sep.outputs[0];Y=sep.outputs[1]
base=ramp(z,[(0,(1.0,.40,.13)),(.035,(.86,.36,.17)),(.085,(.42,.27,.27)),(.17,(.13,.18,.33)),(.33,(.032,.075,.20)),(1,(.006,.016,.055))])
glow=math_('POWER',math_('MAXIMUM',math_('ADD',math_('MULTIPLY',X,.10),math_('MULTIPLY',Y,.995)),0.0),7.0)
back=ramp(z,[(0,(.20,.20,.33)),(.06,(.15,.17,.32)),(.2,(.06,.10,.23)),(.4,(.022,.05,.145)),(1,(.006,.016,.055))])
sky=mixc(glow,back,base)
den=math_('ADD',z,.055);cu=math_('DIVIDE',X,den);cv=math_('DIVIDE',Y,den)
def cl(dx,dy,seed,sx,sy,det=9):
    co=node(nt,'ShaderNodeCombineXYZ');L.new(math_('MULTIPLY_ADD',cu,sx,dx),co.inputs[0]);L.new(math_('MULTIPLY_ADD',cv,sy,dy),co.inputs[1]);co.inputs[2].default_value=seed
    n=node(nt,'ShaderNodeTexNoise',Scale=1.0,Detail=det,Roughness=.56,Distortion=.35);L.new(co.outputs[0],n.inputs['Vector']);return n.outputs[0]
sd={'city':3.1,'mountains':8.4,'foothills':14.2,'coast':21.7}[region]
c1=cl(0,0,sd,.22,.62);c2=cl(0,-.10,sd,.22,.62)
dens=math_('MULTIPLY',math_('SUBTRACT',c1,.50),5.2,clamp=True);edge=math_('MULTIPLY_ADD',math_('SUBTRACT',c1,c2),6.0,.42,clamp=True)
lowc=ramp(z,[(0,(1.25,.42,.15)),(.07,(1.05,.33,.20)),(.16,(.50,.20,.24)),(.32,(.11,.10,.19)),(1,(.012,.02,.05))])
hic=ramp(z,[(0,(.42,.17,.13)),(.08,(.22,.12,.16)),(.2,(.055,.065,.13)),(.4,(.014,.028,.075)),(1,(.004,.01,.03))])
ccol=mixc(edge,hic,lowc);ccol=mixc(math_('SUBTRACT',1.0,glow),ccol,mixc(.6,ccol,(.05,.07,.15)))
fade=ramp(z,[(0,(0,0,0)),(.02,(.5,.5,.5)),(.07,(1,1,1)),(1,(1,1,1))]);dens=math_('MULTIPLY',dens,math_('MULTIPLY',fade,.82))
sky=mixc(dens,sky,ccol);L.new(sky,bg.inputs[0]);lp=nt.nodes.new('ShaderNodeLightPath');L.new(math_('ADD',math_('MULTIPLY',lp.outputs['Is Diffuse Ray'],1.9),math_('ADD',1.0,math_('MULTIPLY',lp.outputs['Is Glossy Ray'],.25))),bg.inputs[1])
# ---------- asphalt
def asphalt():
    m=mat('asphalt',(.03,.032,.036),.5);nt=m.node_tree;L=nt.links;b=nt.nodes['Principled BSDF']
    uv=nt.nodes.new('ShaderNodeUVMap');uv.uv_map='UVMap'
    def nz(s,d,r,sc=(1,1,1)):
        mp=nt.nodes.new('ShaderNodeMapping');mp.inputs['Scale'].default_value=sc;L.new(uv.outputs[0],mp.inputs[0]);n=node(nt,'ShaderNodeTexNoise',Scale=s,Detail=d,Roughness=r);L.new(mp.outputs[0],n.inputs['Vector']);return n.outputs[0]
    agg=nz(95,3,.7);big=nz(.55,6,.58,(1,.28,1));trk=nt.nodes.new('ShaderNodeSeparateXYZ');L.new(uv.outputs[0],trk.inputs[0])
    M=lambda op,a,b_=None,c=None,cl=False:_m(nt,L,op,a,b_,c,cl)
    t=M('ABSOLUTE',M('SUBTRACT',M('ABSOLUTE',M('SUBTRACT',M('PINGPONG',M('ADD',trk.outputs[0],1.8),3.6),1.8)),.82))
    wheel=M('SUBTRACT',1.0,M('DIVIDE',t,.42),None,True)
    wet=M('ADD',M('MULTIPLY',M('SUBTRACT',big,.47),5.5),M('MULTIPLY',wheel,.34),None,True)
    rough=M('MULTIPLY_ADD',M('SUBTRACT',1.0,wet),.36,.10);L.new(M('MULTIPLY_ADD',agg,.10,rough),b.inputs['Roughness'])
    col=ramp(M('MULTIPLY_ADD',wet,-.30,agg),[(.15,(.006,.007,.009)),(.5,(.022,.023,.027)),(.85,(.075,.076,.082))],nt,L);L.new(col,b.inputs['Base Color'])
    bp=node(nt,'ShaderNodeBump',Distance=.006);L.new(M('MULTIPLY',agg,M('MULTIPLY_ADD',wet,-.82,1.0)),bp.inputs['Height']);bp.inputs['Strength'].default_value=.55;L.new(bp.outputs[0],b.inputs['Normal'])
    b.inputs['Specular IOR Level'].default_value=.62;return m
def _m(nt,L,op,a,b=None,c=None,clamp=False):
    n=nt.nodes.new('ShaderNodeMath');n.operation=op;n.use_clamp=clamp
    for i,x in enumerate((a,b,c)):
        if x is None: continue
        if isinstance(x,(int,float)): n.inputs[i].default_value=x
        else: L.new(x,n.inputs[i])
    return n.outputs[0]
def paint(name,col):
    m=mat(name,col,.42);nt=m.node_tree;L=nt.links;b=nt.nodes['Principled BSDF'];g=nt.nodes.new('ShaderNodeNewGeometry')
    n=node(nt,'ShaderNodeTexNoise',Scale=14,Detail=8,Roughness=.72);L.new(g.outputs['Position'],n.inputs['Vector'])
    f=_m(nt,L,'MULTIPLY',_m(nt,L,'SUBTRACT',n.outputs[0],.57),9.0,None,True);L.new(mixc(f,col,(.03,.032,.036),nt=nt,L=L),b.inputs['Base Color'])
    return m
ys=np.concatenate([np.arange(-6,60,.5),np.arange(60,200,2),np.arange(200,900,8)])
def ribbon(name,u0,u1,m,lift=0,cols=1):
    us=np.linspace(u0,u1,cols+1);v=[];uv=[];f=[]
    for y in ys:
        for u in us: v.append((u+cx(y),y,cz(y)+lift-.018*abs(u+1.8)*.6));uv.append((u,y))
    n=cols+1
    for i in range(len(ys)-1):
        for k in range(cols): a=i*n+k;f.append((a,a+1,a+n+1,a+n))
    return obj(name,v,f,m,uv,True)
ribbon('road',-6.5,2.9,asphalt(),0,12)
wp=paint('white',(.72,.73,.74));yp=paint('yellow',(.80,.42,.035))
for a,b,m in ((-5.42,-5.28,wp),(1.66,1.80,wp),(-1.98,-1.86,yp),(-1.70,-1.58,yp)): ribbon('l',a,b,m,.006)
# raised amber markers down the centre line
mk=mat('marker',(.5,.25,.03),.3,emit=(1,.50,.10),es=1.4);pts=[]
for y in np.arange(9,170,12): pts.append(boxm(-1.835+cx(y),-1.725+cx(y),y-.04,y+.04,cz(y)+.004,cz(y)+.022))
v,f,_=join(pts);obj('markers',v,f,mk)
# ---------- ground
water=region=='coast'
def gz(x,y):
    u=x-cx(y);d=max(0,u-2.9) if u>0 else max(0,-6.5-u)
    e=cz(y)-.05-.62*min(1,d/3.4)+(.0 if water else .62*min(1,max(0,d-3.4)/5))
    n=.10*math.sin(x*.7+y*.21)+.08*math.sin(y*.53-x*.3)+.25*math.sin(x*.05+1)*math.sin(y*.031)
    if water: return e-.9*min(1,max(0,d-1.5)/3)
    return e+n*min(1,d/2)+max(0,(abs(u)-60))*.012
def ground():
    m=mat('ground',(.05,.045,.028),.95);nt=m.node_tree;L=nt.links;b=nt.nodes['Principled BSDF'];g=nt.nodes.new('ShaderNodeNewGeometry')
    n=node(nt,'ShaderNodeTexNoise',Scale=.35,Detail=10,Roughness=.7);L.new(g.outputs['Position'],n.inputs['Vector']);L.new(ramp(n.outputs[0],[(.3,(.016,.020,.009)),(.52,(.050,.044,.022)),(.75,(.115,.088,.045))],nt,L),b.inputs['Base Color'])
    n2=node(nt,'ShaderNodeTexNoise',Scale=9,Detail=6,Roughness=.7);L.new(g.outputs['Position'],n2.inputs['Vector']);bp=node(nt,'ShaderNodeBump',Distance=.12,Strength=.8);L.new(n2.outputs[0],bp.inputs['Height']);L.new(bp.outputs[0],b.inputs['Normal']);return m
xs=np.unique(np.concatenate([np.arange(-14,12,.5),np.arange(-60,60,4),np.arange(-900,901,60)]));gy=np.concatenate([np.arange(-6,60,1),np.arange(60,300,6),np.arange(300,3200,80)])
v=[];f=[]
for y in gy:
    for x in xs:
        xx=x+cx(y);z0=gz(xx,y);u=x
        if -6.6<u<3.0: z0=cz(y)-.35
        v.append((xx,y,z0))
n=len(xs)
for i in range(len(gy)-1):
    for k in range(n-1): a=i*n+k;f.append((a,a+1,a+n+1,a+n))
obj('ground',v,f,ground(),None,True)
# ---------- scatter through geometry nodes
def scatter(name,protos,pos,yaw,scl,idx,tilt=None):
    col=D.collections.new(name+'_p')
    for i,p in enumerate(protos):
        p.name=f'{name}_{i:02d}'
        for c in list(p.users_collection): c.objects.unlink(p)
        col.objects.link(p)
    me=D.meshes.new(name);n=len(pos);me.vertices.add(n);me.vertices.foreach_set('co',np.asarray(pos,dtype=np.float32).ravel())
    r=np.zeros((n,3),dtype=np.float32);r[:,2]=yaw
    if tilt is not None: r[:,:2]=tilt
    a=me.attributes.new('rot','FLOAT_VECTOR','POINT');a.data.foreach_set('vector',r.ravel())
    a=me.attributes.new('scl','FLOAT','POINT');a.data.foreach_set('value',np.asarray(scl,dtype=np.float32))
    a=me.attributes.new('idx','INT','POINT');a.data.foreach_set('value',np.asarray(idx,dtype=np.int32))
    o=D.objects.new(name,me);sc.collection.objects.link(o)
    g=D.node_groups.new(name,'GeometryNodeTree');g.interface.new_socket('Geometry',in_out='INPUT',socket_type='NodeSocketGeometry');g.interface.new_socket('Geometry',in_out='OUTPUT',socket_type='NodeSocketGeometry')
    N=g.nodes;i=N.new('NodeGroupInput');q=N.new('NodeGroupOutput');ip=N.new('GeometryNodeInstanceOnPoints');ci=N.new('GeometryNodeCollectionInfo')
    ci.inputs['Collection'].default_value=col;ci.inputs['Separate Children'].default_value=True;ci.inputs['Reset Children'].default_value=True
    def at(nm,t): k=N.new('GeometryNodeInputNamedAttribute');k.data_type=t;k.inputs['Name'].default_value=nm;return [s for s in k.outputs if s.enabled][0]
    k=g.links;k.new(i.outputs[0],ip.inputs['Points']);k.new(ci.outputs[0],ip.inputs['Instance']);ip.inputs['Pick Instance'].default_value=True
    k.new(at('idx','INT'),ip.inputs['Instance Index']);k.new(at('rot','FLOAT_VECTOR'),ip.inputs['Rotation']);k.new(at('scl','FLOAT'),ip.inputs['Scale']);k.new(ip.outputs[0],q.inputs[0])
    o.modifiers.new('g','NODES').node_group=g;return o
def tuft(seed,nb,h,m,spread=.16):
    r=random.Random(seed);v=[];f=[]
    for _ in range(nb):
        a=r.uniform(0,6.28);d=spread*math.sqrt(r.random());x,y=d*math.cos(a),d*math.sin(a);hh=h*r.uniform(.45,1.15);ln=r.uniform(.1,.55)*hh;b=r.uniform(0,6.28);wd=r.uniform(.003,.007);o=len(v)
        dx,dy=math.cos(b),math.sin(b)
        for t in (0,.5,1):
            c=(x+dx*ln*t*t,y+dy*ln*t*t,hh*t*(1-.15*t));ww=wd*(1-t*.9);v+= [(c[0]-dy*ww,c[1]+dx*ww,c[2]),(c[0]+dy*ww,c[1]-dx*ww,c[2])]
        f+=[(o,o+1,o+3,o+2),(o+2,o+3,o+5,o+4)]
    return obj('t',v,f,m,None,True)
gm=[mat('g1',(.17,.125,.055),.8,trans=.0),mat('g2',(.10,.095,.036),.8),mat('g3',(.23,.17,.09),.8)]
protos=[tuft(i,46 if i<6 else 26,.30+.10*(i%3),gm[i%3]) for i in range(8)]
pos=[];n=int(A.get('grass',52000));k=0
while len(pos)<n:
    y=3+75*random.random()**1.7;side=random.random()<.55
    d=random.random()**1.5*(16 if y<30 else 30);x=(2.95+d if side else -6.55-d)+cx(y)
    if water and d>2.6: continue
    pos.append((x,y,gz(x,y)-.02))
pos=np.array(pos);n=len(pos);scatter('grass',protos,pos,rng.uniform(0,6.28,n),rng.uniform(.55,1.3,n)*(1+pos[:,1]*.006),rng.integers(0,8,n),rng.normal(0,.13,(n,2)))
# ---------- trees
bark=mat('bark',(.035,.026,.02),.95);needle=mat('needle',(.020,.036,.014),.75);twig=mat('twig',(.045,.036,.030),.95)
def pine(seed):
    r=random.Random(seed);h=r.uniform(15,20);v,f=tube([(.12*math.sin(t*3+seed),.1*math.cos(t*2),h*t) for t in np.linspace(0,1,9)],[.24*(1-t*.86) for t in np.linspace(0,1,9)],8);parts=[(v,f)];nv=[];nf=[];bv=[]
    start=r.uniform(.42,.58);nbr=r.randint(44,58)
    for i in range(nbr):
        t=start+(1-start)*(i/nbr)**.85;zz=h*t;q=(t-start)/(1-start);ln=(2.9*(1-q)**.75*(.55+.45*min(1,q*5))+.35)*r.uniform(.55,1.25);a=r.uniform(0,6.28);up=r.uniform(-.05,.35)+.5*q
        p=[(ln*s*math.cos(a),ln*s*math.sin(a),zz+ln*(up*s+.22*s*s)) for s in (0,.4,.75,1)];parts.append(tube(p,[.05,.035,.022,.01],4,False))
        for s in np.linspace(.35,1.02,max(3,int(ln*3.2))):
            for _ in range(2):
                c=np.array([ln*s*math.cos(a)+r.gauss(0,.2),ln*s*math.sin(a)+r.gauss(0,.2),zz+ln*(up*s+.22*s*s)+r.gauss(.05,.13)])
                for _ in range(26):
                    d=np.array([r.gauss(0,1),r.gauss(0,1),r.gauss(.45,.8)]);d/=np.linalg.norm(d);l=r.uniform(.2,.38);sd=np.cross(d,[r.random(),r.random(),1]);sd=sd/np.linalg.norm(sd)*.011;o=len(nv);nv+=[c-sd,c+sd,c+d*l];nf.append((o,o+1,o+2))
    v,f,_=join(parts);nb=len(f);o=len(v);return obj('pine',v+nv,f+[tuple(o+k for k in q) for q in nf],None,None,False,[bark,needle],[0]*nb+[1]*len(nf))
def bare(seed):
    r=random.Random(seed);parts=[]
    def grow(p,d,l,rad,dep):
        p=np.array(p,float);d=np.array(d,float);path=[p];q=d
        for i in range(3): q=q+np.array([r.gauss(0,.13),r.gauss(0,.13),.06]);q/=np.linalg.norm(q);p=p+q*l/3;path.append(p)
        parts.append(tube(path,[rad,rad*.9,rad*.8,rad*.68],6 if dep>3 else 3,False))
        if dep==0: return
        for k in range(r.choice((2,3,3)) if dep>1 else 4):
            s=np.array([r.gauss(0,1),r.gauss(0,1),r.gauss(0,.45)]);s/=np.linalg.norm(s);grow(p if k<2 else path[2],q*.95+s*r.uniform(.45,.85),l*r.uniform(.62,.84),rad*r.uniform(.5,.68),dep-1)
    grow((0,0,0),(0,0,1),r.uniform(3.2,4.6),.20,6);v,f,_=join(parts);return obj('bare',v,f,twig)
P1=[pine(i) for i in range(5)]+[bare(20+i) for i in range(4)]
pos=[];idx=[];scl=[];cap={'city':.088,'foothills':.10,'mountains':.085,'coast':.06}[region];tries=0;target=int(A.get('trees',3600))
while len(pos)<target and tries<200000:
    tries+=1;y=60+900*random.random()**1.25;side=-1 if random.random()<.5 else 1;off=(20+random.random()**1.9*330);x=cx(y)+(-6.5-off if side<0 else 3+off)
    i=random.randrange(5) if random.random()<.84 else 5+random.randrange(4);s=random.uniform(.34,1.12);h=(17.5 if i<5 else 13.5)*s
    if (h-1.3+gz(x,y))/y>cap*random.uniform(.72,1.12): continue
    if water and y<520: continue
    sx=x/y*F
    if region=='city' and -40*F/1000<sx<215*F/1000 and h/y>.030: continue
    pos.append((x,y,gz(x,y)-.2));idx.append(i);scl.append(s)
n=len(pos);print('trees',n)
if n: scatter('trees',P1,pos,rng.uniform(0,6.28,n),scl,idx)
# ---------- street lamps
steel=mat('steel',(.20,.21,.22),.38,.9);lens=mat('lens',(.9,.8,.6),.3,emit=(1,.66,.30),es=55);dead=mat('dead',(.16,.17,.18),.25)
LY=[36+12.5*i for i in range(10)];LAMPS=[];POSTS=[]
for i,y in enumerate(LY):
    bx=-8.0+cx(y);b=gz(bx,y);H=7.6;top=cz(y)+H
    arc=[(bx,y,b-.2),(bx,y,b+3),(bx,y,top-.9)]+[(bx+2.35*math.sin(a),y,top-.9+.82*(1-math.cos(a))) for a in np.linspace(.2,1.45,8)]
    v,f=tube(arc,[.10,.085,.065]+[.05]*8,12);obj('pole',v,f,steel,None,True)
    hx=bx+2.35+.36;hz=top-.12;v,f=boxm(-.42,.42,-.15,.15,-.05,.07);v=[(p[0]*(1 if p[2]<0 else .8)+hx,p[1]*(1 if p[2]<0 else .6)+y,p[2]+hz) for p in v];o=obj('head',v,f,steel);bv=o.modifiers.new('b','BEVEL');bv.width=.03;bv.segments=3
    v,f=boxm(hx-.33,hx+.33,y-.115,y+.115,hz-.075,hz-.052);lo=obj('lens',v,f,lens);LAMPS.append([lo,None])
    if 1:
        l=D.lights.new('lamp','SPOT');l.energy=15000;l.color=(1,.64,.30);l.spot_size=math.radians(142);l.spot_blend=.75;l.shadow_soft_size=.2;q=D.objects.new('lamp',l);q.location=(hx,y,hz-.1);sc.collection.objects.link(q);LAMPS[-1][1]=q
# ---------- roadside delineators
pw=mat('postw',(.62,.63,.64),.5);am=mat('amber',(.9,.4,.03),.25,emit=(1,.42,.05),es=1.7);bs=mat('pbase',(.02,.02,.02),.6)
for i in range(posts):
    y=8+9.5*i;x=3.55+cx(y);b=cz(y)-.10;yaw=.12
    for z0,z1,wd,m in ((-.1,1.08,.052,pw),(.80,1.0,.045,am)):
        v,f=boxm(-wd,wd,(-.012 if m is pw else -.017),(.012 if m is pw else -.0125),z0,z1);o=obj('post',rot(v,yaw,(x,y,b)),f,m);POSTS.append((i,o))
# ---------- green guide sign, square to the camera so live text can sit on it
px=lambda X,Y,d:((X-VX)/F*d,d,EYE-(Y-VY)/F*d)
if SIGN:
    sx,sy,sw,sh=SIGN;d=15.4 if view=='desk' else 25.0;a=px(sx,sy+sh,d);b=px(sx+sw,sy,d);x0,z0,x1,z1=a[0],a[2],b[0],b[2]
    def rr(x0,z0,x1,z1,r,y,m,n=8):
        v=[]
        for (px_,pz,a0) in ((x1-r,z1-r,0),(x0+r,z1-r,90),(x0+r,z0+r,180),(x1-r,z0+r,270)):
            for k in range(n+1): t=math.radians(a0+90*k/n);v.append((px_+r*math.cos(t),y,pz+r*math.sin(t)))
        return obj('sg',v,[tuple(range(len(v)))[::-1]],m)
    k=d/F;u=(392 if view=='desk' else 192*1.7)/392
    grn=mat('grn',(.006,.115,.062),.62,emit=(.004,.13,.07),es=.55);nt2=grn.node_tree;g=nt2.nodes.new('ShaderNodeNewGeometry');vr=node(nt2,'ShaderNodeTexVoronoi',Scale=17);nt2.links.new(g.outputs['Position'],vr.inputs['Vector']);b_=nt2.nodes['Principled BSDF']
    s3=nt2.nodes.new('ShaderNodeSeparateXYZ');nt2.links.new(g.outputs['Position'],s3.inputs[0]);e=_m(nt2,nt2.links,'MULTIPLY_ADD',vr.outputs['Distance'],-.16,_m(nt2,nt2.links,'MULTIPLY_ADD',s3.outputs[2],-.085,.98));nt2.links.new(e,b_.inputs['Emission Strength'])
    wh=mat('swh',(.7,.7,.7),.35,emit=(.9,.95,1),es=.62);al=mat('alu',(.35,.36,.37),.45,.8)
    rr(x0+.01,z0+.01,x1-.01,z1-.01,15*k*u,d+.03,al)
    e1=5.5*k*u;e2=8.6*k*u;R=15*k*u
    rr(x0,z0,x1,z1,R,d,grn);rr(x0+e1,z0+e1,x1-e1,z1-e1,R-e1,d-.004,wh);rr(x0+e2,z0+e2,x1-e2,z1-e2,R-e2,d-.008,grn)
    if view=='desk':
        for t in (.17,.83):
            x=x0+(x1-x0)*t;v,f=boxm(x-.075,x+.075,d+.05,d+.2,gz(x,d)-.3,z1-.15);obj('sp',v,f,al)
    else:
        x=x0+(x1-x0)*.93;v,f=tube([(x,d+.45,gz(x,d)-.3),(x,d+.45,z1+.25)],[.21,.16],18);obj('sp',v,f,al,None,True)
        for q in (.24,.76): zz=z0+(z1-z0)*q;v,f=tube([(x0+.4,d+.2,zz),(x+.3,d+.2,zz)],[.07,.07],10);obj('arm',v,f,al,None,True)
# ---------- what is at the end of the road
def windows():
    m=mat('bld',(.030,.034,.046),.35);nt=m.node_tree;L=nt.links;b=nt.nodes['Principled BSDF'];uv=nt.nodes.new('ShaderNodeUVMap');uv.uv_map='UVMap';s=nt.nodes.new('ShaderNodeSeparateXYZ');L.new(uv.outputs[0],s.inputs[0]);M=lambda *a,**k:_m(nt,L,*a,**k)
    U,Vv=s.outputs[0],s.outputs[1];fu,fv=M('FRACT',U),M('FRACT',Vv);iw=M('MULTIPLY',M('MULTIPLY',M('GREATER_THAN',fu,.16),M('LESS_THAN',fu,.84)),M('MULTIPLY',M('GREATER_THAN',fv,.25),M('LESS_THAN',fv,.80)))
    c=nt.nodes.new('ShaderNodeCombineXYZ');L.new(M('FLOOR',U),c.inputs[0]);L.new(M('FLOOR',Vv),c.inputs[1]);wn=nt.nodes.new('ShaderNodeTexWhiteNoise');wn.noise_dimensions='2D';L.new(c.outputs[0],wn.inputs['Vector'])
    c2=nt.nodes.new('ShaderNodeCombineXYZ');L.new(M('FLOOR',M('DIVIDE',U,5.0)),c2.inputs[0]);L.new(M('FLOOR',Vv),c2.inputs[1]);w2=nt.nodes.new('ShaderNodeTexWhiteNoise');w2.noise_dimensions='2D';L.new(c2.outputs[0],w2.inputs['Vector'])
    on=M('GREATER_THAN',M('ADD',M('MULTIPLY',wn.outputs['Value'],.6),M('MULTIPLY',w2.outputs['Value'],.4)),.655);ss=nt.nodes.new('ShaderNodeSeparateColor');L.new(wn.outputs['Color'],ss.inputs[0])
    L.new(mixc(ss.outputs[1],(1,.62,.28),(.95,.90,.80),nt=nt,L=L),b.inputs['Emission Color']);L.new(M('MULTIPLY',M('MULTIPLY',iw,on),M('MULTIPLY_ADD',ss.outputs[2],1.0,.30)),b.inputs['Emission Strength'])
    L.new(M('MULTIPLY_ADD',iw,-.28,.5),b.inputs['Roughness']);return m
if region=='city':
    wm=windows();red=mat('red',(.5,.02,.02),.4,emit=(1,.06,.03),es=30);crown=mat('crown',(.5,.5,.5),.4,emit=(1,.80,.52),es=1.3);r=random.Random(11);zb=cz(1700)-1
    def bld(x,y,wd,dp,h,yaw=.35,z0=0,cu=3.4,cv=4.1):
        hw,hd=wd/2,dp/2;v=[];uv=[];f=[];o=r.random()*400//1
        for (ax,ay),(bx,by),l in (((-hw,-hd),(hw,-hd),wd),((hw,-hd),(hw,hd),dp),((hw,hd),(-hw,hd),wd),((-hw,hd),(-hw,-hd),dp)):
            k=len(v);v+=[(ax,ay,z0),(bx,by,z0),(bx,by,z0+h),(ax,ay,z0+h)];uv+=[(o,o+z0//cv),(o+round(l/cu),o+z0//cv),(o+round(l/cu),o+z0//cv+round(h/cv)),(o,o+z0//cv+round(h/cv))];f.append((k,k+1,k+2,k+3));o+=31
        k=len(v);v+=[(-hw,-hd,z0+h),(hw,-hd,z0+h),(hw,hd,z0+h),(-hw,hd,z0+h)];uv+=[(.01,.01)]*4;f.append((k,k+1,k+2,k+3))
        return obj('b',rot(v,yaw,(x,y,zb)),f,wm,uv)
    Y0=1480;c=lambda sx:(78+(sx-78)*1.32)/1000*Y0
    # PNC Plaza: stepped shaft, curved lantern, mast
    x=c(78);bld(x,Y0,40,40,118);bld(x,Y0,33,33,20,z0=118);bld(x,Y0,25,25,12,z0=138)
    v=[];f=[]
    for i,t in enumerate(np.linspace(0,1,7)):
        q=11*(1-t**2.2)+.6
        for a in range(4): v.append((q*(1 if a in(1,2) else -1),q*(1 if a>1 else -1),150+15*t))
    for i in range(6):
        for a in range(4): f.append((i*4+a,i*4+(a+1)%4,i*4+4+(a+1)%4,i*4+4+a))
    obj('lantern',rot(v,.35,(x,Y0,zb)),f,crown,None,True);v,f=tube([(x,Y0,zb+164),(x,Y0,zb+190)],[.9,.25],6);obj('mast',v,f,mat('ms',(.1,.1,.1),.5));v,f=boxm(x-1.1,x+1.1,Y0-1,Y0+1,zb+189,zb+191.5);obj('bk',v,f,red)
    for sx,dy,wd,dp,h in ((22,60,46,34,86),(48,-40,34,34,104),(118,30,36,40,124),(150,-30,48,30,72),(104,140,34,30,92),(182,80,40,36,58),(-8,120,44,30,52),(206,-10,34,30,40),(64,200,60,30,64),(136,190,56,30,52),(-34,40,52,30,30),(238,60,60,34,30),(168,-120,60,30,34),(28,-160,64,30,34),(92,-170,56,28,42),(-60,150,60,30,24),(268,120,70,30,22),(300,0,60,30,16)):
        yaw=.35+r.choice((0,0,1.5708));bld(c(sx),Y0+dy,wd,dp,h,yaw)
        if h>80: bld(c(sx),Y0+dy,wd*.6,dp*.6,6,yaw,z0=h);v,f=boxm(c(sx)-.8,c(sx)+.8,Y0+dy-.8,Y0+dy+.8,zb+h+6,zb+h+8);obj('bk',v,f,red)
    # scattered town lights below the towers
    tl=mat('tl',(1,.7,.4),.5,emit=(1,.62,.30),es=7);parts=[]
    for _ in range(240):
        y=r.uniform(900,1650);x=y*r.gauss(.10,.13);z_=r.uniform(3,11);q=r.uniform(.25,.6);parts.append(boxm(x-q,x+q,y-q,y+q,cz(y)+z_,cz(y)+z_+q*1.6))
    v,f,_=join(parts);obj('townlights',v,f,tl)
def ridge(y,h,base,seed,col,xw=2.2,det=5,spine=None):
    n=4800;X_=np.linspace(-xw*y,xw*y,n);rr_=np.random.default_rng(seed);H_=np.zeros(n)
    if spine:
        # Long, overlapping spurs frame the valley. Shorter scales add crags
        # and tree lines without changing the silhouette at the road.
        Z=y*np.interp(X_/y,np.arange(-1,1.01,.2),spine)
        for o in range(det):
            knots=np.linspace(-xw,xw,32*2**o+1)
            Z+=h*.59**o*np.interp(X_/y,knots,rr_.uniform(-1,1,len(knots)))
    else:
        for o in range(det+4): fr=1.7*1.93**o/(xw*y);H_+=(1-2*np.abs(np.sin(X_*fr*math.pi*.5+rr_.uniform(0,6.28))))*(.52**o)
        H_=(H_-H_.min())/(H_.max()-H_.min());Z=base+h*H_
    Z+=rr_.normal(0,.0010*y,n)*.8
    v=[(a,y,-60) for a in X_]+[(a,y,b) for a,b in zip(X_,Z)];obj('ridge',v,[(i,i+1,n+i+1,n+i) for i in range(n-1)],mat('rg',col,1))
if region=='mountains':
    ridge(1050,16,0,3,(.018,.028,.022),det=7,spine=[.16,.16,.12,.10,.07,.04,.02,.07,.11,.14,.17])
    ridge(1850,35,0,9,(.022,.032,.04),det=7,spine=[.16,.13,.10,.08,.06,.05,.09,.14,.16,.12,.14])
    ridge(2900,52,0,5,(.03,.04,.045),det=7,spine=[.16,.17,.16,.15,.12,.08,.06,.09,.14,.17,.15])
    ridge(4100,78,0,8,(.04,.05,.07),det=7,spine=[.20,.18,.16,.14,.10,.12,.15,.16,.13,.19,.20])
    ridge(5800,85,0,12,(.05,.06,.09),det=7,spine=[.17,.17,.19,.19,.17,.14,.16,.18,.17,.18,.17])
if region=='foothills':
    ridge(2200,22,0,5,(.03,.04,.045),spine=[.09,.10,.08,.09,.08,.045,.04,.07,.08,.10,.09])
    ridge(3600,45,0,8,(.04,.05,.07),spine=[.12,.11,.13,.11,.10,.085,.06,.09,.12,.13,.11])
    ridge(4800,55,0,11,(.04,.05,.07),spine=[.11,.14,.13,.12,.13,.10,.08,.12,.13,.11,.13])
    wt=mat('wt',(.42,.44,.46),.4);x,y=38,305;zz=cz(y);prof=[(0,24),(2.2,24.3),(4.6,26),(5.6,28.6),(5.4,31),(4,33.4),(1.8,34.9),(.2,35.4)]
    v=[];f=[]
    for q,h in prof:
        for a in range(28): v.append((x+q*math.cos(a*math.tau/28),y+q*math.sin(a*math.tau/28),zz+h))
    for i in range(len(prof)-1):
        for a in range(28): f.append((i*28+a,i*28+(a+1)%28,i*28+28+(a+1)%28,i*28+28+a))
    obj('tank',v,f,wt,None,True);v,f=tube([(x,y,zz-2),(x,y,zz+25)],[1.0,1.0],14);obj('riser',v,f,wt,None,True)
    for a in range(6): v,f=tube([(x+6.6*math.cos(a*math.tau/6),y+6.6*math.sin(a*math.tau/6),zz-2),(x+5.2*math.cos(a*math.tau/6),y+5.2*math.sin(a*math.tau/6),zz+28)],.24,6);obj('leg',v,f,wt)
if water:
    m=mat('water',(.006,.014,.020),.07);nt2=m.node_tree;g=nt2.nodes.new('ShaderNodeNewGeometry');mp=nt2.nodes.new('ShaderNodeMapping');mp.inputs['Scale'].default_value=(.5,1.3,1);nt2.links.new(g.outputs['Position'],mp.inputs[0]);n1=node(nt2,'ShaderNodeTexNoise',Scale=.8,Detail=7,Roughness=.6);nt2.links.new(mp.outputs[0],n1.inputs['Vector']);bp=node(nt2,'ShaderNodeBump',Distance=.10,Strength=.6);nt2.links.new(n1.outputs[0],bp.inputs['Height']);nt2.links.new(bp.outputs[0],nt2.nodes['Principled BSDF'].inputs['Normal'])
    obj('water',[(-9000,-10,-.95),(9000,-10,-.95),(9000,16000,-.95),(-9000,16000,-.95)],[(0,1,2,3)],m)
    wh=mat('lhw',(.72,.73,.72),.6);rf=mat('lhr',(.30,.035,.022),.5);dk=mat('lhd',(.03,.03,.035),.6);wl=mat('lhl',(1,.8,.5),.4,emit=(1,.68,.34),es=7);x,y,zz=24,130,-.95;S_=1.15
    def bx(a,b,c_,d_,e,f_,m): v,f=boxm(a*S_,b*S_,c_*S_,d_*S_,e*S_,f_*S_);obj('lh',rot(v,.32,(x,y,zz)),f,m)
    for i in (-4.4,0,4.4):
        for j in (-4.4,0,4.4): bx(i-.16,i+.16,j-.16,j+.16,-1,2.4,dk)
    bx(-6,6,-6,6,2.4,2.75,dk);bx(-4.2,4.2,-4.2,4.2,2.75,6.0,wh)
    for i in np.arange(-5.9,6,1.18): bx(i-.04,i+.04,-5.95,-5.87,2.75,3.75,wh)
    bx(-5.95,5.95,-5.96,-5.86,3.7,3.8,wh)
    for i in (-2.6,0,2.6): bx(i-.5,i+.5,-4.26,-4.19,3.7,5.2,wl);bx(4.19,4.26,i-.5,i+.5,3.7,5.2,wh)
    e=5.0*S_;t=1.35*S_;v=[(-e,-e,6*S_),(e,-e,6*S_),(e,e,6*S_),(-e,e,6*S_),(-t,-t,8.6*S_),(t,-t,8.6*S_),(t,t,8.6*S_),(-t,t,8.6*S_)];obj('roof',rot(v,.32,(x,y,zz)),[(0,1,5,4),(1,2,6,5),(2,3,7,6),(3,0,4,7),(4,5,6,7)],rf)
    bx(-1.5,1.5,-1.5,1.5,8.6,8.85,dk);bx(-.95,.95,-.95,.95,8.85,10.3,wl);t=1.35*S_;v=[(-t,-t,10.3*S_),(t,-t,10.3*S_),(t,t,10.3*S_),(-t,t,10.3*S_),(0,0,11.7*S_)];obj('cap',rot(v,.32,(x,y,zz)),[(0,1,4),(1,2,4),(2,3,4),(3,0,4)],rf)
    ridge(5200,10,1,4,(.02,.026,.03))
# ---------- headlights
for hx in (-.62,.62):
    l=D.lights.new('hl','SPOT');l.energy=5200;l.color=(1,.93,.82);l.spot_size=math.radians(56);l.spot_blend=.9;l.shadow_soft_size=.07;o=D.objects.new('hl',l);o.location=(hx,2.5,.66);o.rotation_euler=(math.radians(86.6),0,-hx*.03);sc.collection.objects.link(o)
# ---------- car interior
if view=='desk':
    ln=lambda X,Y,d:px(X,Y,d)
    pt=mat('paintwork',(.010,.014,.024),.36,.35,coat=.35);v=[];f=[];nx=60+PAD//13
    prof=[(2.75,487),(2.4,492),(2.0,500),(1.7,509),(1.45,522),(1.4,560)]
    for d_,Y in prof:
        for i in range(nx+1):
            X=-60-PAD+(1560+2*PAD)*i/nx;q=(X-720)/760;v.append(ln(X,Y+34*abs(q)**2.4+(-5*math.exp(-((abs(q)-.42)/.05)**2) if d_>1.45 else 0),d_))
    for j in range(len(prof)-1):
        for i in range(nx): a=j*(nx+1)+i;f.append((a,a+1,a+nx+2,a+nx+1))
    obj('hood',v,f,pt,None,True)
    lea=mat('leather',(.020,.021,.025),.52);nt2=lea.node_tree;g=nt2.nodes.new('ShaderNodeNewGeometry');vr=node(nt2,'ShaderNodeTexVoronoi',Scale=520);nt2.links.new(g.outputs['Position'],vr.inputs['Vector']);nz=node(nt2,'ShaderNodeTexNoise',Scale=60,Detail=4);nt2.links.new(g.outputs['Position'],nz.inputs['Vector']);bp=node(nt2,'ShaderNodeBump',Distance=.0006,Strength=.45);nt2.links.new(_m(nt2,nt2.links,'ADD',vr.outputs['Distance'],nz.outputs[0]),bp.inputs['Height']);nt2.links.new(bp.outputs[0],nt2.nodes['Principled BSDF'].inputs['Normal'])
    arch=lambda X:40*abs((X-720)/760)**2.1
    prof=[(1.25,521,1),(1.05,522,1),(.92,526,1),(.84,532,1),(.79,539,.98),(.765,547,.95),(.755,556,.9),(.757,566,.8),(.775,574,.7)]
    v=[];f=[]
    for d_,Y,k in prof:
        for i in range(nx+1): X=-60-PAD+(1560+2*PAD)*i/nx;v.append(ln(X,Y+arch(X)*k,d_))
    for j in range(len(prof)-1):
        for i in range(nx): a=j*(nx+1)+i;f.append((a,a+1,a+nx+2,a+nx+1))
    obj('pad',v,f,lea,None,True)
    th=mat('thread',(.20,.185,.165),.8);parts=[]
    NS=210+round(2*PAD/7)
    for i in range(NS):
        X=-20-PAD+(1480+2*PAD)*i/NS
        for Y,d_ in ((536.5,.8055),):
            a=ln(X,Y+arch(X)*.985,d_-.0018);b=ln(X+4.6,Y+arch(X+4.6)*.985,d_-.0018);parts.append(tube([a,b],.0008,5))
    v,f,_=join(parts);obj('stitch',v,f,th)
    v,f=boxm(-1.2,1.2,.775,.80,px(0,1000,.775)[2],px(0,560,.775)[2]);obj('face',v,f,mat('face',(.010,.011,.014),.55))
    # glass display spanning the dash
    def rrect(X0,Y0,X1,Y1,R,d_,m,th_=None,n=14):
        v=[]
        for (a,b,t0) in ((X1-R,Y0+R,0),(X0+R,Y0+R,90),(X0+R,Y1-R,180),(X1-R,Y1-R,270)):
            for k in range(n+1): t=math.radians(t0+90*k/n);v.append(ln(a+R*math.cos(t),b-R*math.sin(t),d_))
        N=len(v);f=[tuple(range(N))[::-1]]
        if th_: v+=[(p[0],p[1]+th_,p[2]) for p in v];f+=[(i,(i+1)%N,N+(i+1)%N,N+i) for i in range(N)]
        return obj('rr',v,f,m)
    rim=mat('rim',(.30,.31,.33),.28,1);o=rrect(20,594,1420,926,30,.757,rim,.02);b=o.modifiers.new('b','BEVEL');b.width=.0012;b.segments=3
    rrect(23,597,1417,923,27,.7545,mat('glass',(.0045,.0065,.012),.06,0,coat=1,spec=.35))
    led=mat('led',(1,1,1),.3,emit=(.42,.62,1.0),es=.55);v,f=boxm(-.57,.57,.768,.772,px(0,588.6,.768)[2],px(0,587,.768)[2]);obj('led',v,f,led)
    blk=mat('blk',(.004,.004,.005),1)
    for q in (boxm(-3,3,-2.2,-2.1,-1,3),boxm(-3,3,-2.2,.55,EYE+.62,EYE+.66),boxm(-3,3,-2.2,1.2,-.2,-.1),boxm(-1.35,-1.3,-2.2,.75,-.3,3),boxm(1.3,1.35,-2.2,.75,-.3,3)): obj('cabin',q[0],q[1],blk)
    def area(loc,rt,sz,e,c):
        l=D.lights.new('a','AREA');l.energy=e;l.color=c;l.size=sz;o=D.objects.new('a',l);o.location=loc;o.rotation_euler=rt;sc.collection.objects.link(o)
    area((0,.2,EYE+.5),(math.radians(24),0,0),.9,26,(.60,.72,1))
    area((0,-.55,EYE+.42),(math.radians(78),0,0),1.5,5,(1,.80,.66))
hz={'city':((.10,.12,.20),(.50,.27,.20),2300),'foothills':((.10,.12,.20),(.36,.25,.29),3000),'mountains':((.065,.085,.155),(.27,.19,.25),3800),'coast':((.12,.13,.20),(.52,.29,.22),2600)}[region]
for m in D.materials:
    if m.name in ('led','glass','rim','leather','thread','face','blk','paintwork'): continue
    nt=m.node_tree;L=nt.links;o=[n for n in nt.nodes if n.type=='OUTPUT_MATERIAL'][0];src=o.inputs[0].links[0].from_socket
    cd=nt.nodes.new('ShaderNodeCameraData');lp=nt.nodes.new('ShaderNodeLightPath');dd=_m(nt,L,'MAXIMUM',_m(nt,L,'SUBTRACT',cd.outputs['View Distance'],25.0),0.0)
    fac=_m(nt,L,'MULTIPLY',_m(nt,L,'SUBTRACT',1.0,_m(nt,L,'EXPONENT',_m(nt,L,'DIVIDE',dd,-hz[2]))),lp.outputs['Is Camera Ray'])
    em=nt.nodes.new('ShaderNodeEmission');L.new(mixc(_m(nt,L,'DIVIDE',dd,hz[2]*1.6,None,True),hz[0],hz[1],nt=nt,L=L),em.inputs[0]);mx_=nt.nodes.new('ShaderNodeMixShader');L.new(fac,mx_.inputs[0]);L.new(src,mx_.inputs[1]);L.new(em.outputs[0],mx_.inputs[2]);L.new(mx_.outputs[0],o.inputs[0])
# ---------- camera & render
cam=D.cameras.new('c');co=D.objects.new('c',cam);sc.collection.objects.link(co);sc.camera=co;co.location=(0,0,EYE);co.rotation_euler=(math.pi/2,0,0)
mx=max(WIDE,Hh);cam.sensor_width=36;cam.lens=F/mx*36;cam.shift_x=(W/2-VX)/mx;cam.shift_y=(VY-Hh/2)/mx;cam.clip_start=.05;cam.clip_end=30000
r=sc.render;r.engine='CYCLES';r.resolution_x=WIDE;r.resolution_y=Hh;r.resolution_percentage=int(scale*100)
pr=bpy.context.preferences.addons['cycles'].preferences;pr.compute_device_type='METAL';pr.get_devices()
for d_ in pr.devices: d_.use=d_.type=='METAL'
c=sc.cycles;c.device='GPU';c.samples=spp;c.use_adaptive_sampling=True;c.adaptive_threshold=.012;c.use_denoising=True;c.denoiser='OPENIMAGEDENOISE';c.max_bounces=6;c.diffuse_bounces=2;c.glossy_bounces=4;c.sample_clamp_indirect=6;c.caustics_reflective=False;c.caustics_refractive=False
vl=sc.view_layers[0];vl.use_pass_z=True
sc.view_settings.view_transform='Raw'
im=r.image_settings
try: im.media_type='MULTI_LAYER_IMAGE'
except Exception: pass
im.file_format='OPEN_EXR_MULTILAYER';im.color_depth='16';r.use_persistent_data=True
def job(name,lit,posts,bd=None):
    for i,(lo,q) in enumerate(LAMPS): lo.data.materials[0]=lens if i<lit else dead;q.hide_render=i>=lit
    for i,o in POSTS: o.hide_render=i>=posts
    r.use_border=r.use_crop_to_border=bool(bd)
    if bd: r.border_min_x=bd[0]/W;r.border_max_x=bd[2]/W;r.border_min_y=1-bd[3]/Hh;r.border_max_y=1-bd[1]/Hh
    r.filepath=OUT+name+'.exr';bpy.ops.render.render(write_still=True);print('DONE',name,flush=True)
# states=lamps renders every lamp count, 0 to 10, as <out>_0 .. <out>_10. Without it, one frame with lit=N.
if A.get('states')=='lamps':
    for n in range(11): job(f'{out}_{n}',n,posts)
else: job(out,lit,posts)
