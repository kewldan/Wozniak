import bpy, sys, math, os, time
from mathutils import Vector
a=sys.argv[sys.argv.index("--")+1:]
OUT,RES,SPP=a[0],int(a[1]),int(a[2]); NAMES=a[3:]
FONT="/tmp/wzdeck/render/Manrope800.ttf"
bpy.ops.wm.read_factory_settings(use_empty=True)
S=bpy.context.scene
S.render.engine="CYCLES"
p=bpy.context.preferences.addons["cycles"].preferences
p.compute_device_type="METAL"; p.get_devices()
for d in p.devices: d.use=(d.type=="METAL")
c=S.cycles; c.device="GPU"; c.samples=SPP; c.use_adaptive_sampling=True; c.adaptive_threshold=0.015
c.use_denoising=True; c.denoiser="OPENIMAGEDENOISE"
c.max_bounces=20; c.transmission_bounces=20; c.glossy_bounces=8; c.transparent_max_bounces=16; c.caustics_refractive=True
c.sample_clamp_indirect=6
S.render.film_transparent=True; c.film_transparent_glass=False
S.render.image_settings.file_format="PNG"; S.render.image_settings.color_mode="RGBA"; S.render.image_settings.color_depth="8"
S.view_settings.view_transform="Standard"; S.view_settings.look="None"
def lin(h):
    h=h.lstrip("#"); v=[int(h[i:i+2],16)/255 for i in (0,2,4)]
    return tuple((x/12.92 if x<=.04045 else ((x+.055)/1.055)**2.4) for x in v)
w=bpy.data.worlds.new("w"); S.world=w; w.use_nodes=True; nt=w.node_tree; nt.nodes.clear()
N=nt.nodes.new; L=nt.links.new
LIGHT=os.environ.get("LIGHT")=="1"
o=N("ShaderNodeOutputWorld"); tc=N("ShaderNodeTexCoord"); acc=None
def strip(axis,stops,strength):
    """band of colour along a tilted axis; stops: (position -1..1, hex)"""
    global acc
    d=N("ShaderNodeVectorMath"); d.operation="DOT_PRODUCT"; d.inputs[1].default_value=Vector(axis).normalized(); L(tc.outputs["Generated"],d.inputs[0])
    m=N("ShaderNodeMapRange"); m.inputs[1].default_value=-1; m.inputs[2].default_value=1; L(d.outputs["Value"],m.inputs[0])
    r=N("ShaderNodeValToRGB"); e=r.color_ramp.elements; stops=[((p+1)/2,c) for p,c in stops]
    e[0].position=stops[0][0]; e[0].color=(*lin(stops[0][1]),1); e[1].position=stops[-1][0]; e[1].color=(*lin(stops[-1][1]),1)
    for p,c in stops[1:-1]: q=e.new(p); q.color=(*lin(c),1)
    L(m.outputs[0],r.inputs[0]); bg=N("ShaderNodeBackground"); bg.inputs[1].default_value=strength; L(r.outputs[0],bg.inputs[0])
    if acc is None: acc=bg
    else: ad=N("ShaderNodeAddShader"); L(acc.outputs[0],ad.inputs[0]); L(bg.outputs[0],ad.inputs[1]); acc=ad
K="#000000"
def rainbow(c,w): return [(-1,K),(c-w,K),(c-.72*w,"#7A1024"),(c-.42*w,"#FF4A1E"),(c-.12*w,"#F2C230"),(c+.12*w,"#3FD07A"),(c+.42*w,"#1E6BFF"),(c+.74*w,"#2A1AA0"),(c+w,K),(1,K)]
if LIGHT: strip((0,0,1),[(-1,"#8FC0F5"),(-.1,"#EAF4FF"),(.1,"#FFFFFF"),(.6,"#D4E8FF"),(1,"#FFFFFF")],1)
else:
    strip((0,.0,1),[(-1,"#020817"),(-.4,"#0A2470"),(-.1,"#030A1E"),(.22,"#060F2C"),(.55,"#0E3088"),(.8,"#0A1A48"),(1,"#C8D6FF")],1)
    strip((.75,.25,.62),rainbow(-.30,.075),1.9); strip((-.8,.2,.55),rainbow(-.62,.07),1.7)
    strip((.45,.85,-.30),rainbow(.80,.07),2.0); strip((.35,-.9,.25),rainbow(.78,.06),1.8)
    strip((.9,-.1,.42),[(-1,K),(-.60,K),(-.54,"#E6EEFF"),(-.40,"#E6EEFF"),(-.34,K),(.62,K),(.67,"#FFFFFF"),(.80,"#C9D8FF"),(.86,K),(1,K)],1.5)
L(acc.outputs[0],o.inputs[0])
def area(loc,size,power,col=(1,1,1),tgt=(0,0,0)):
    l=bpy.data.lights.new("a","AREA"); l.shape="RECTANGLE"; l.size,l.size_y=size; l.energy=power; l.color=col
    ob=bpy.data.objects.new("a",l); ob.location=loc; ob.rotation_euler=(Vector(tgt)-Vector(loc)).to_track_quat("-Z","Y").to_euler(); S.collection.objects.link(ob)
area((-5,-5,6),(1.6,7),900); area((6,-3,3),(1.0,6),620,(.80,.90,1)); area((0,5,6),(8,2),500); area((2,-7,-4),(6,.6),160,(.55,.75,1))
GL=[]
def glass(name,tint="#0077FF",dens=1.2,rough=0.0,disp=.045,ior=1.48,coat=.45,coat_col='#B9C8FF'):
    M=bpy.data.materials.new(name); M.use_nodes=True; t=M.node_tree; t.nodes.clear(); N=t.nodes.new; L=t.links.new
    out=N("ShaderNodeOutputMaterial"); g=N("ShaderNodeBsdfGlass"); g.name="G"; g.inputs["Color"].default_value=(1,1,1,1); g.inputs["IOR"].default_value=ior; g.inputs["Roughness"].default_value=rough
    GL.append((g,ior,disp)); gl=N("ShaderNodeBsdfAnisotropic"); gl.inputs["Color"].default_value=(*lin(coat_col),1); gl.inputs["Roughness"].default_value=.03
    mix=N("ShaderNodeMixShader"); mix.inputs[0].default_value=coat; L(g.outputs[0],mix.inputs[1]); L(gl.outputs[0],mix.inputs[2]); L(mix.outputs[0],out.inputs[0])
    if dens>0:
        v=N("ShaderNodeVolumeAbsorption"); v.inputs["Color"].default_value=(*lin(tint),1); v.inputs["Density"].default_value=dens; L(v.outputs[0],out.inputs["Volume"])
    return M
def solid(name,col,rough=.25,emit=0):
    M=bpy.data.materials.new(name); M.use_nodes=True; b=M.node_tree.nodes["Principled BSDF"]
    b.inputs["Base Color"].default_value=(*lin(col),1); b.inputs["Roughness"].default_value=rough; b.inputs["Coat Weight"].default_value=.6
    if emit: b.inputs["Emission Color"].default_value=(*lin(col),1); b.inputs["Emission Strength"].default_value=emit
    return M
BLUE=glass("blue","#2F6BFF",.75); DEEP=glass("deep","#0077FF",2.2); CLEAR=glass("clear","#A8DCFF",.3); FROST=glass("frost","#CFE4FF",.5,rough=.28)
NUM=glass("num","#169CFF",1.0,disp=.025,ior=1.3); TRAY=glass("tray","#A8DCFF",.15,disp=.01,ior=1.12); REDS=solid("reds","#F0525F",.25)
GHOST=glass("ghost","#DCEEFF",.10,disp=.03,ior=1.2,coat=.12)
WHITE=solid("white","#FFFFFF",.18,.25); AMBER=glass("amber","#FF9A1F",2.4); RED=glass("red","#FF3B4A",2.4)
root=None
def add(ob,mat):
    S.collection.objects.link(ob) if ob.name not in S.collection.objects else None
    if mat: ob.data.materials.clear(); ob.data.materials.append(mat)
    ob.parent=root; return ob
def smooth(ob):
    for f in ob.data.polygons: f.use_smooth=True
def box(sz,loc,mat,r=.12,seg=8):
    import bmesh
    me=bpy.data.meshes.new("b"); bm=bmesh.new(); bmesh.ops.create_cube(bm,size=1)
    for v in bm.verts: v.co=Vector((v.co.x*sz[0],v.co.y*sz[1],v.co.z*sz[2]))
    r=min(r,min(sz)*.49)
    bmesh.ops.bevel(bm,geom=bm.edges[:],offset=r,segments=seg,profile=.5,affect="EDGES"); bm.to_mesh(me); bm.free()
    ob=bpy.data.objects.new("b",me); ob.location=loc; smooth(ob); return add(ob,mat)
def lathe(prof,mat,loc=(0,0,0),axis="Z",seg=128):
    vs=[];fs=[];n=len(prof)
    for k in range(seg):
        t=2*math.pi*k/seg
        for rr,z in prof: vs.append((rr*math.cos(t),rr*math.sin(t),z) if axis=="Z" else (rr*math.cos(t),z,rr*math.sin(t)))
    closed=prof[0][0]>1e-6
    for k in range(seg):
        k2=(k+1)%seg
        for i in range(n if closed else n-1):
            j=(i+1)%n; fs.append((k*n+i,k2*n+i,k2*n+j,k*n+j))
    import bmesh
    me=bpy.data.meshes.new("l"); me.from_pydata(vs,[],fs); bm=bmesh.new(); bm.from_mesh(me); bmesh.ops.remove_doubles(bm,verts=bm.verts,dist=1e-5); bmesh.ops.dissolve_degenerate(bm,dist=1e-6,edges=bm.edges); bmesh.ops.recalc_face_normals(bm,faces=bm.faces); bm.to_mesh(me); bm.free()
    ob=bpy.data.objects.new("l",me); ob.location=loc; smooth(ob); return add(ob,mat)
def disc(R,h,b,mat,loc=(0,0,0),axis="Z",n=10):
    P=[(0,-h/2)]+[(R-b+b*math.sin(t*math.pi/2/n),-h/2+b-b*math.cos(t*math.pi/2/n)) for t in range(n+1)]+[(R-b+b*math.cos(t*math.pi/2/n),h/2-b+b*math.sin(t*math.pi/2/n)) for t in range(n+1)]+[(0,h/2)]
    return lathe(P,mat,loc,axis)
def torus(R,r1,mat,loc=(0,0,0),axis="Y",rot=(0,0,0),n=48):
    ob=lathe([(R+r1*math.cos(2*math.pi*k/n),r1*math.sin(2*math.pi*k/n)) for k in range(n)],mat,loc,axis,160); ob.rotation_euler=rot; return ob
def capsule(R,h,mat,loc=(0,0,0),rot=(0,0,0),n=20):
    P=[(R*math.sin(t*math.pi/2/n),-h/2+R-R*math.cos(t*math.pi/2/n)) for t in range(n+1)]+[(R*math.cos(t*math.pi/2/n),h/2-R+R*math.sin(t*math.pi/2/n)) for t in range(n+1)]
    ob=lathe(P,mat,loc,"Z",96); ob.rotation_euler=rot; return ob
def curve(polys,depth,bev,mat,loc=(0,0,0),res=24):
    cu=bpy.data.curves.new("c","CURVE"); cu.dimensions="2D"; cu.fill_mode="BOTH"; cu.extrude=depth/2-bev; cu.bevel_depth=bev; cu.bevel_resolution=8; cu.resolution_u=res; cu.offset=-bev
    for pts in polys:
        s=cu.splines.new("BEZIER"); s.bezier_points.add(len(pts)-1); s.use_cyclic_u=True
        for b,(co,h1,h2) in zip(s.bezier_points,pts):
            b.handle_left_type=b.handle_right_type="FREE"; b.co=(*co,0); b.handle_left=(*h1,0); b.handle_right=(*h2,0)
    ob=bpy.data.objects.new("c",cu); ob.rotation_euler=(math.pi/2,0,0); ob.location=loc; return add(ob,mat)
def svg(cmds,scale):
    # cmds: list of (type, coords) absolute, returns bezier pts
    P=[];f=lambda x,y:((x-627)*scale,(627-y)*scale)
    for t,*v in cmds:
        if t in "ML": q=f(*v); P.append([q,q,q]); 
        elif t=="C": P[-1][2]=f(v[0],v[1]); q=f(v[4],v[5]); P.append([q,f(v[2],v[3]),q])
    if math.dist(P[0][0],P[-1][0])<1e-6: P[0][1]=P[-1][1]; P.pop()
    for i in range(len(P)):  # straight segments get 1/3 handles
        A,B=P[i],P[(i+1)%len(P)]
        if A[2]==A[0] and B[1]==B[0]:
            A[2]=tuple(A[0][k]+(B[0][k]-A[0][k])/3 for k in (0,1)); B[1]=tuple(B[0][k]+(A[0][k]-B[0][k])/3 for k in (0,1))
    return [tuple(x) for x in P]
SQ=[("M",627,0),("C",1242,0,1254,12,1254,627),("C",1254,1242,1242,1254,627,1254),("C",12,1254,0,1242,0,627),("C",0,12,12,0,627,0)]
WL=[("M",211,381),("L",354,381),("C",354,642,474,728,555,750),("L",552,381),("L",688,381),("C",688,693,848,746,922,753),("L",918,381),("L",1045,381),("L",1044,885),("L",930,885),("C",826,885,736,840,664,754),("L",664,885),("L",580,885),("C",436,885,211,750,211,381)]
def text(s,size,depth,bev,mat,loc=(0,0,0),space=1):
    cu=bpy.data.curves.new("t","FONT"); cu.body=s; cu.font=bpy.data.fonts.load(FONT,check_existing=True); cu.size=size; cu.align_x="CENTER"; cu.align_y="CENTER"
    cu.extrude=depth/2-bev; cu.bevel_depth=bev; cu.bevel_resolution=8; cu.resolution_u=24; cu.space_character=space; cu.offset=-bev*.35
    ob=bpy.data.objects.new("t",cu); ob.rotation_euler=(math.pi/2,0,0); ob.location=loc; return add(ob,mat)
ICON=(math.radians(14),0,math.radians(-26))
def o_w():   curve([svg(SQ,2.6/1254)],.75,.13,BLUE); curve([svg(WL,2.6/1254)],.22,.022,WHITE,(0,-.42,0)); return (math.radians(10),math.radians(-4),math.radians(-30)),3.7
def o_n3():  text("3",3.2,.8,.12,NUM); return (math.radians(6),0,math.radians(-22)),3.0
def o_n1():  text("1",3.2,.8,.12,NUM); return (math.radians(6),0,math.radians(-22)),3.0
def o_n100():text("100%",3.2,.8,.12,NUM,space=.98); return (math.radians(6),0,math.radians(-14)),9.0
def o_term():
    box((2.5,.5,1.9),(0,0,0),BLUE,.24); text(">",1.15,.2,.05,WHITE,(-.45,-.38,.02)); box((.62,.18,.15),(.42,-.38,-.33),WHITE,.06); return ICON,3.4
def o_db():
    for z in (-.78,0,.78): disc(1.12,.62,.17,BLUE if z else CLEAR,(0,0,z))
    return (math.radians(24),0,0),3.5
def o_win():
    box((2.6,.42,2.0),(0,0,0),CLEAR,.22); box((2.2,.16,.2),(0,-.33,.66),WHITE,.07)
    for i,h in enumerate((.55,.85,.7,1.08)): box((.34,.26,h),(-.78+i*.52,-.36,-.72+h/2),BLUE,.1)
    return ICON,3.5
def o_agent():
    for k,z in enumerate((.72,0,-.72)):
        box((2.5,1.1,.6),(0,0,z),BLUE if k!=1 else CLEAR,.18); box((.9,.1,.1),(.45,-.6,z),WHITE,.045); disc(.09,.1,.03,WHITE,(-.85,-.6,z),"Y")
    return (math.radians(18),0,math.radians(-28)),3.7
def o_clock():
    disc(1.25,.4,.16,CLEAR,(0,0,0),"Y"); torus(1.25,.21,BLUE,(0,0,0))
    a=box((.17,.14,.92),(0,-.36,.38),WHITE,.07); b=box((.17,.14,.68),(.27,-.36,-.0),WHITE,.07); b.rotation_euler=(0,math.radians(90),0); b.location=(.26,-.36,0); return ICON,3.5
def o_ring(): torus(1.2,.36,BLUE); return (math.radians(28),math.radians(18),math.radians(-38)),3.5
def o_ring2(): torus(.92,.25,BLUE,(-.62,0,0),rot=(0,0,math.radians(20))); torus(.92,.25,CLEAR,(.62,0,0),rot=(math.radians(82),0,0)); return (math.radians(16),0,math.radians(-18)),4.0
def o_ball(): lathe([(math.sin(math.pi*k/64)*1.2,-math.cos(math.pi*k/64)*1.2) for k in range(65)],CLEAR); return (0,0,0),2.7
def o_pill(): capsule(.55,2.6,BLUE); return (math.radians(20),math.radians(38),0),3.0
def o_nights():
    for i in range(7):
        x=(i-3)*1.3
        capsule(.5,2.7,BLUE if i<4 else GHOST,(x,0,0))
    return (math.radians(12),0,math.radians(-20)),10.2
def o_cubes():
    for i in range(7):
        c=box((1.25,1.25,1.25),((i-3)*2.15,0,0),BLUE if i<4 else GHOST,.17); c.rotation_euler=(0,0,math.radians(32))
    return (math.radians(20),0,0),15.6
def o_cubesA(k=(0,1,2,3),m=None):
    for i in k:
        c=box((1.25,1.25,1.25),((i-3)*2.15,0,0),m or BLUE,.13); c.rotation_euler=(0,0,math.radians(26+i*7))
    return (math.radians(20),0,0),15.6
def o_cubesB(): return o_cubesA((4,5,6),GHOST)
def link(x,ang,mat,gap=0,L=.62,R=.62,r=.26,n=220,m=48):
    """stadium-shaped chain link lying in a plane turned by ang around X; gap>0 leaves it broken on the near side"""
    per=4*L+2*math.pi*R
    def P(t):
        t%=per
        if t<2*L: return Vector((-L+t,-R,0)),Vector((1,0,0))
        t-=2*L
        if t<math.pi*R: a=t/R-math.pi/2; return Vector((L+R*math.cos(a),R*math.sin(a),0)),Vector((-math.sin(a),math.cos(a),0))
        t-=math.pi*R
        if t<2*L: return Vector((L-t,R,0)),Vector((-1,0,0))
        t-=2*L; a=t/R+math.pi/2; return Vector((-L+R*math.cos(a),R*math.sin(a),0)),Vector((-math.sin(a),math.cos(a),0))
    rings=[]; up=Vector((0,0,1))
    if gap:
        t0,t1=L+gap/2,L+per-gap/2; k=14
        ts=[(t0+r*.6*(1-math.cos(i*math.pi/2/k)),max(.02,math.sin(i*math.pi/2/k))) for i in range(k)]+[(t0+r*.6+(t1-t0-1.2*r)*i/n,1) for i in range(n+1)]+[(t1-r*.6*(1-math.cos(i*math.pi/2/k)),max(.02,math.sin(i*math.pi/2/k))) for i in range(k-1,-1,-1)]
    else: ts=[(per*i/n,1) for i in range(n)]
    vs=[];fs=[]
    for t,q in ts:
        c,d=P(t); sd=d.cross(up)
        for j in range(m): a=2*math.pi*j/m; vs.append(c+(sd*math.cos(a)+up*math.sin(a))*r*q)
    N=len(ts)
    for i in range(N if not gap else N-1):
        for j in range(m): fs.append((i*m+j,((i+1)%N)*m+j,((i+1)%N)*m+(j+1)%m,i*m+(j+1)%m))
    if gap: fs.append(tuple(range(m-1,-1,-1))); fs.append(tuple((N-1)*m+j for j in range(m)))
    import bmesh
    me=bpy.data.meshes.new("k"); me.from_pydata(vs,[],fs); bm=bmesh.new(); bm.from_mesh(me); bmesh.ops.recalc_face_normals(bm,faces=bm.faces); bm.to_mesh(me); bm.free()
    ob=bpy.data.objects.new("k",me); ob.location=(x,0,0); ob.rotation_euler=(math.radians(ang),0,0); smooth(ob); return add(ob,mat)
def o_chain():
    d=2*(.62+.62)-2*.26-.03
    link(-d,52,BLUE); link(0,-38,solid("rc","#E02236",.16),gap=.62); link(d,52,BLUE)
    return (math.radians(8),math.radians(16),math.radians(-14)),7.9
def o_bell():
    K=[(.0,1.12),(.26,1.09),(.50,.95),(.66,.70),(.72,.35),(.76,-.02),(.86,-.36),(1.06,-.62),(1.20,-.78),(1.22,-.90),(1.12,-.98),(.95,-1.0)]
    P=[]
    for i in range(len(K)-1):  # Catmull-Rom through the control points
        a,b,c,d=K[max(i-1,0)],K[i],K[i+1],K[min(i+2,len(K)-1)]
        for j in range(12):
            t=j/12; P.append(tuple(.5*(2*b[k]+(c[k]-a[k])*t+(2*a[k]-5*b[k]+4*c[k]-d[k])*t*t+(3*b[k]-a[k]-3*c[k]+d[k])*t**3) for k in(0,1)))
    P=[(max(r,0),z) for r,z in P]+[K[-1]]; P[0]=(0,1.12)
    for _ in range(140): P=[P[0]]+[tuple((P[i-1][k]+2*P[i][k]+P[i+1][k])/4 for k in(0,1)) for i in range(1,len(P)-1)]+[P[-1]]
    P+=[(.5,-1.0),(0,-1.0)]
    lathe(P,BLUE)
    lathe([(.36*math.sin(math.pi*k/40),-1.2-.36*math.cos(math.pi*k/40)*.8) for k in range(41)],BLUE)
    torus(.17,.075,BLUE,(0,0,1.33))
    lathe([(.37*math.sin(math.pi*k/48),-.37*math.cos(math.pi*k/48)) for k in range(49)],solid("rb","#E02236",.14),(.70,-.62,.80))
    return (math.radians(10),math.radians(15),0),3.9
def drawer(cx,cy,dx,dy,front,axis,m1):
    # open tray: bottom + walls, plus a front plate
    t=.09; h=.8; z=.0
    box((dx,dy,t),(cx,cy,z-h/2),m1,.03)
    for s1 in (-1,1): box((t,dy,h),(cx+s1*(dx-t)/2,cy,z),m1,.03); box((dx,t,h),(cx,cy+s1*(dy-t)/2,z),m1,.03)
def o_drawers():
    fr=solid("fr","#C9DCF6",.45); kn=solid("kn","#0B1B33",.3)
    ox,oy=.55,-.35
    box((3.5,1.2,1.7),(ox-.25,oy+1.5,0),fr,.07); box((1.2,3.0,1.7),(ox-2.4,oy-.6,0),fr,.07)
    drawer(ox-.45,oy+.1,1.5,1.7,0,"y",TRAY); box((1.75,.2,1.1),(ox-.45,oy-.85,0),BLUE,.07); box((.6,.12,.12),(ox-.45,oy-1.02,.1),kn,.05)
    drawer(ox-1.7,oy-.1,.3,1.1,0,"x",TRAY); box((.2,1.3,1.1),(ox-1.45,oy-.05,0),REDS,.07); box((.12,.45,.12),(ox-1.31,oy-.05,.1),kn,.05)
    return (math.radians(38),0,math.radians(-40)),7.7
cam=bpy.data.cameras.new("cam"); co=bpy.data.objects.new("cam",cam); S.collection.objects.link(co); S.camera=co
cam.lens=62; cam.sensor_width=36; co.rotation_euler=(math.pi/2,0,0)
for n in NAMES:
    t=time.time(); root=bpy.data.objects.new("root",None); S.collection.objects.link(root)
    rot,W=globals()["o_"+n](); root.rotation_mode="ZYX"; root.rotation_euler=rot
    asp=1 if W<6 else (.42 if n in("n100","nights","cubes","cubesA","cubesB") else .7)
    S.render.resolution_x=RES if asp==1 else int(RES*1.6); S.render.resolution_y=int(S.render.resolution_x*asp); S.render.resolution_percentage=100
    co.location=(0,-W*62/36,0); 
    for ch,sg in (("r",-1),("g",0),("b",1)):
        for g,ior,d in GL: g.inputs["IOR"].default_value=ior+sg*d
        S.render.filepath=f"{OUT}/{n}_{ch}.png"; bpy.ops.render.render(write_still=True)
    print("DONE",n,round(time.time()-t,1),flush=True)
    for ob in list(root.children): bpy.data.objects.remove(ob,do_unlink=True)
    bpy.data.objects.remove(root,do_unlink=True)
