import json,math,heapq,sys,os,collections
S=os.path.dirname(os.path.abspath(__file__))
d=json.load(open(S+'/work/us64.json'))
K=math.cos(math.radians(35.3));s=1290/((-75.45+84.33)*K)
P=lambda lo,la:(92+(lo+84.33)*K*s,150+(36.6-la)*s)
def dist(a,b):
    return math.hypot((a[0]-b[0])*K*111.32,(a[1]-b[1])*110.95)
G=collections.defaultdict(dict);ends=set()
for w in d['elements']:
    refs=[r.strip() for r in w['tags'].get('ref','').split(';')]
    if 'US 64' not in refs and 'US 64 Bypass' not in refs: continue
    pen=1 if 'US 64' in refs else 1.15
    g=[(round(p['lon'],6),round(p['lat'],6)) for p in w['geometry']]
    ends|={g[0],g[-1]}
    for a,b in zip(g,g[1:]):
        c=dist(a,b)*pen;G[a][b]=min(c,G[a].get(b,9e9));G[b][a]=G[a][b]
E=sorted(ends)
for i,a in enumerate(E):
    for b in E[i+1:]:
        if b[0]-a[0]>.02: break
        x=dist(a,b)
        if x<1.6 and b not in G[a]: G[a][b]=G[b][a]=x*4+.05
near=lambda lo,la:min(G,key=lambda n:dist(n,(lo,la)))
A=near(-84.034,35.088);B=near(-75.670,35.908)
D={A:0};pr={};h=[(0,A)]
while h:
    c,n=heapq.heappop(h)
    if n==B: break
    if c>D[n]: continue
    for m,x in G[n].items():
        if c+x<D.get(m,9e9): D[m]=c+x;pr[m]=n;heapq.heappush(h,(c+x,m))
r=[B]
while r[-1]!=A: r.append(pr[r[-1]])
r.reverse()
cum=[0]
for a,b in zip(r,r[1:]): cum.append(cum[-1]+dist(a,b))
L=cum[-1];print('pts',len(r),'km',round(L,1),'mi',round(L/1.609))
T={'Murphy':(-84.034,35.088),'Hayesville':(-83.818,35.046),'Franklin':(-83.382,35.182),'Highlands':(-83.197,35.053),'Cashiers':(-83.099,35.113),'Brevard':(-82.734,35.233),'Hendersonville':(-82.461,35.319),'Lake Lure':(-82.205,35.428),'Rutherfordton':(-81.957,35.369),'Morganton':(-81.685,35.745),'Lenoir':(-81.539,35.914),'Taylorsville':(-81.176,35.922),'Statesville':(-80.887,35.783),'Mocksville':(-80.561,35.894),'Lexington':(-80.253,35.824),'Asheboro':(-79.814,35.708),'Siler City':(-79.462,35.723),'Pittsboro':(-79.177,35.720),'Apex':(-78.850,35.733),'Cary':(-78.781,35.77),'Raleigh':(-78.639,35.780),'Knightdale':(-78.49,35.80),'Zebulon':(-78.315,35.824),'Rocky Mount':(-77.798,35.938),'Tarboro':(-77.536,35.897),'Williamston':(-77.055,35.855),'Plymouth':(-76.749,35.867),'Columbia':(-76.252,35.918),'Manteo':(-75.670,35.908)}
out={}
for n,p in T.items():
    i=min(range(len(r)),key=lambda i:dist(r[i],p));out[n]=(cum[i]/L,dist(r[i],p))
KN=[(0,0),(10,out['Brevard'][0]),(30,out['Lexington'][0]),(45,out['Rocky Mount'][0]),(60,1)]
def H(t):
    for a,b in zip(KN,KN[1:]):
        if t<=b[1]+1e-9: return a[0]+(t-a[1])/(b[1]-a[1])*(b[0]-a[0])
for n,(t,o) in out.items(): print(f'{n:16s} mi {t*L/1.609:6.1f}  h {H(t):6.2f}  off {o:.1f}km')
# simplify (Douglas-Peucker in map units)
q=[(*P(*p),c/L) for p,c in zip(r,cum)]
def dp(a,b,e,keep):
    st=[(a,b)]
    while st:
        a,b=st.pop();ax,ay,_=q[a];bx,by,_=q[b];l=math.hypot(bx-ax,by-ay) or 1e-9;m=0;mi=0
        for i in range(a+1,b):
            v=abs((bx-ax)*(ay-q[i][1])-(ax-q[i][0])*(by-ay))/l
            if v>m:m=v;mi=i
        if m>e: keep.add(mi);st+=[(a,mi),(mi,b)]
keep={0,len(q)-1};dp(0,len(q)-1,.45,keep)
pts=[[round(q[i][0],1),round(q[i][1],1),round(q[i][2],5)] for i in sorted(keep)]
print('simplified',len(pts),'KN',KN)
json.dump({'pts':pts,'KN':KN,'towns':[[n,round(H(t),2),*[round(v,1) for v in P(*T[n])]] for n,(t,o) in out.items()],'miles':L/1.609},open(S+'/route64.json','w'))
