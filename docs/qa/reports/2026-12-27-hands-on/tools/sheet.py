from PIL import Image,ImageDraw
import glob,sys,re
pat,lo=sys.argv[1],int(sys.argv[2]); hi=int(sys.argv[3]) if len(sys.argv)>3 else 999; c=int(sys.argv[4]) if len(sys.argv)>4 else 2
fs=[f for f in sorted(glob.glob(f'/tmp/film/qa/{pat}_*.png')) if lo<=int(re.search(r'_(\d+)_',f[13:]).group(1))<=hi]
W={1:1280,2:900,3:640}[c];ims=[Image.open(f).convert('RGB') for f in fs];ims=[i.resize((W,i.height*W//i.width)) for i in ims]
rows=[ims[k:k+c] for k in range(0,len(ims),c)];hs=[max(i.height for i in r)+16 for r in rows]
s=Image.new('RGB',(W*c,sum(hs)),'black');d=ImageDraw.Draw(s);y=0;k=0
for r,h in zip(rows,hs):
    for x,i in enumerate(r): s.paste(i,(x*W,y+16));d.text((x*W+4,y+2),fs[k][13:],fill='yellow');k+=1
    y+=h
s.save('/tmp/film/sheet.png');print(len(fs),s.size)
