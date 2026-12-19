import json,glob,re,datetime as D
B='/tmp/claude-1000/s/157206826062/scratchpad/trial/'
ds=[('medium','prime-intellect_intellect-4_free'),('low','prime-intellect_intellect-4_freelow')]
tot=[]
for e,d in ds:
  for f in sorted(glob.glob(B+d+'/*/result.json')):
    r=json.load(open(f)); c=r['calls']
    i=sum(x['usage']['input']+x['usage']['cache_read'] for x in c); o=sum(x['usage']['output'] for x in c); th=sum(x['usage']['thinking'] for x in c)
    gem=(i*9091+o*27273)/1e6; glm=(i*5500+o*36400)/1e6
    print(e,f.split('/')[-2],'total %.1f min'%(r['seconds']/60),'answering %.1f min'%(sum(x['seconds'] for x in c)/60),'calls',len(c),'refused',sum(x.get('refused',0) for x in c),'worst',max(x.get('refused',0) for x in c),'in',i,'out',o,'think',th,'neurons gemma %d glm-flash %d'%(gem,glm),'runs/day %.1f %.1f'%(1e4/gem,1e4/glm))
def table(f):
  r=json.load(open(f)); tr=r['trace']; p=next(t for t in tr if t['kind']=='asked')['text']
  name={int(a):b for a,b in re.findall(r'(?m)^- Recipe (\d+): (.+?), \d+ Portions',p)}
  ing={int(a):b for a,b in re.findall(r'(?m)^- Ingredient (\d+): (.+?), in ',p)}
  por={int(a):b for a,b in re.findall(r'(?m)^- Portion (-?\d+): (.+?), (?:fridge|freezer|pantry)',p)}
  n=0
  drafts=[]
  for t in tr:
    if t['kind']=='answered' and t['tool']=='draft_recipe':
      m=re.match(r'Drafted Recipe (-\d+): (.+?)\. Prepare',t['text']); name[int(m[1])]=m[2]+' (new)'
  calls=[t for t in tr if t['kind'] in('called','answered','refused') and t.get('tool')=='check_plan']
  good=[json.loads(calls[k]['text']) for k in range(len(calls)-1) if calls[k]['kind']=='called' and calls[k+1]['kind']=='answered']
  sub=[json.loads(t['text'])['draft_id'] for t in tr if t['kind']=='called' and t['tool']=='submit_plan'][-1]
  pl=good[sub-1]; g={}
  for s in pl['prep_sessions']:
    nm=name.get(s.get('recipe_id')) or ing.get(s.get('ingredient_id'),'?')
    for q in s['portions']:
      if q.get('eat_on'):
        fresh=(q['eat_on'],q['eat_kind'])==(s['on'],s['kind']); g[(q['eat_on'],q['eat_kind'])]=nm+('' if fresh else ' [batch]')
  for u in pl.get('unslotted_portions') or []: g[(u['on'],u['kind'])]=por.get(u['portion_id'],'?')+' [kept]'
  K=['breakfast','lunch','snack','dinner']
  print('\n|Day|'+'|'.join(K)+'|\n|:-|:-|:-|:-|:-|')
  for d in sorted({a for a,_ in g}): print('|'+D.date.fromisoformat(d).strftime('%a %-d %b')+'|'+'|'.join(g.get((d,k),'–') for k in K)+'|')
for f in ['prime-intellect_intellect-4_free/reject-en','prime-intellect_intellect-4_free/reject-it','prime-intellect_intellect-4_free/mealout-en','scripted/reject-en']:
  print('\n#',f); table(B+f+'/result.json')
r=json.load(open(B+'prime-intellect_intellect-4_free/mealout-en/result.json'));p=next(t for t in r['trace'] if t['kind']=='asked')['text']
print(p[p.find('The user\'s Planning Brief'):][:900])
