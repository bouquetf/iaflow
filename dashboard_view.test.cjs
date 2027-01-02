// Optional browser regression checks. See docs/dashboard-requirements.md.
const { test } = require('node:test');
const assert = require('node:assert/strict');
const { readFileSync } = require('node:fs');
const { chromium } = require('playwright-core');

const template = readFileSync('dashboard_view.html', 'utf8');
const candidate = 'a'.repeat(40);
const tested = 'b'.repeat(40);
const time = '2026-01-15T12:05:00Z';

function story(name, run = 'run') {
  const request = {
    type: 'decision.requested', eventId: name, decisionId: 'owner', decisionGroup: 'channel',
    question: 'Choose a reviewer?', options: ['Defer'], revision: candidate, cycle: '001'
  };
  return {
    Story: name, RunID: run, Cycle: '001', Revision: candidate, Started: time, Updated: time,
    Session: 'waiting', Decision: request, History: [request], CI: 'unknown',
    LocalSHA: candidate, RemoteSHA: 'c'.repeat(40), CIAction: 'reconcile-heads',
    LastCI: { revision: tested, ci: 'SUCCESS', timestamp: time }, CIFreshness: 'stale'
  };
}

test('Scoped decisions, keyboard navigation and grouped notifications', async () => {
  const browser = await chromium.launch();
  try {
    for (const width of [360, 1280]) {
      const page = await browser.newPage({ viewport: { width, height: 800 } });
      const errors = [];
      page.on('pageerror', e => errors.push(e.message));
      const initial = { Stories: [], Notifications: true, RefreshSeconds: 300 };
      await page.route('**/*', route => route.fulfill({
        contentType: 'text/html', body: template.replace('SNAPSHOT_DATA', JSON.stringify(initial))
      }));
      await page.addInitScript(() => {
        window.alerts = [];
        window.Notification = class {
          static permission = 'granted';
          static async requestPermission() { return this.permission; }
          constructor(title, options) { window.alerts.push(options.body); }
        };
      });
      await page.goto('https://dashboard.invalid/');
      await page.locator('#notify').click();
      const update = stories => page.evaluate(snapshot => window.iaflowUpdate(snapshot), { ...initial, Stories: stories });
      const a = story('A');
      const b = story('B');
      const c = story('C', 'other');
      const d = story('D');
      delete d.Decision;
      d.Session = 'completed';
      d.Wait = { type: 'phase.changed', eventId: 'wait', phase: 'wait.external', actor: 'operations', message: 'Jenkins #42 <img src=x>' };
      d.History = [d.Wait];
      for (const stories of [[a], [a, b, c, d]]) {
        await update(stories);
        assert.equal(await page.locator('#map button').count(), stories.length);
        assert.match(await page.locator('#map').innerText(),/Human input needed/);
        assert.match(await page.locator('#stories').innerText(),/Business outcome not recorded/);
        const groups = stories.length === 1 ? 1 : 2;
        assert.equal(await page.locator('#attention h2').count(), groups);
        assert.equal(await page.evaluate(() => window.alerts.length), groups);
        assert.equal(await page.locator('img').count(), 0);
        const first = await page.locator('#stories article').first().innerText();
        for (const label of ['Stale', candidate, tested, 'Local SHA', 'Published head', 'c'.repeat(40), 'Tested SHA', 'Tested base', 'Reconcile local']) assert.ok(first.includes(label));
        assert.ok(await page.locator('#attention').innerText().then(x => x.includes('Missing evidence')));
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true);
        await page.locator('#notify').focus();
        await page.keyboard.press('Tab');
        assert.equal(await page.locator('#attention button:focus').count(), 1);
        await page.locator('#map button').first().focus();
        await page.keyboard.press('Enter');
        assert.equal(await page.locator('#story-title:focus').count(), 1);
        for (let i = 0; i < 4; i++) {
          await page.keyboard.press('Tab');
          if (await page.evaluate(() => document.activeElement.textContent.startsWith('Timeline'))) break;
        }
        await page.keyboard.press('Enter');
        assert.equal(await page.locator('#stories details[open] ol').count(), 1);
        await page.keyboard.press('Enter');
      }
      assert.equal(await page.locator('#attention section').first().locator('button').count(), 2);
      await page.locator('#filter').selectOption({ label: 'External waits' });
      assert.match(await page.locator('#stories').innerText(), /External wait[\s\S]*operations[\s\S]*Jenkins #42/);
      assert.equal(await page.locator('img').count(),0);
      for (const [kind, rgb] of [['external', 'rgb(216, 186, 255)'], ['dependency', 'rgb(138, 203, 255)']]) {
        await page.locator('#filter').selectOption({ index: 0 });
        d.Wait.phase = 'wait.' + kind;
        d.DependsOn=['B','A'];
        d.Wait.dependsOn = ['A'];
        await update([a, b, c, d]);
        await page.locator('#map button').filter({ has:page.getByText('D',{exact:true}) }).click();
        const colors = await page.locator('#stories .' + kind).evaluateAll(nodes =>
          nodes.map(node => getComputedStyle(node).color));
        assert.deepEqual(colors, [rgb, rgb]);
      }
      await page.locator('#filter').selectOption({ label: 'Dependency waits' });
      assert.equal(await page.locator('#stories article').count(), 1);
      assert.match(await page.locator('#map').innerText(),/Waiting for A[\s\S]*Depends on · B, A/);
      const unlinked = story('E');
      delete unlinked.Decision.decisionGroup;
      await update([a, b, c, d, unlinked]);
      assert.equal(await page.evaluate(() => window.alerts.length), 3);
      assert.equal(await page.locator('#attention > article').count(), 1);
      const different = story('F');
      different.Decision.options = ['Review'];
      await update([a, b, c, d, unlinked, different]);
      assert.equal(await page.locator('#attention h2').count(), 3);
      assert.equal(await page.evaluate(() => window.alerts.length), 4);
      const later = story('G');
      later.Decision.causationId = 'report';
      later.History.unshift({ type: 'report.available', eventId: 'report' });
      await update([later, story('H')]);
      assert.equal(await page.evaluate(() => window.alerts.length), 5);
      initial.Language = 'fr';
      initial.Stories = [a, { ...b, CIAction: 'verify-heads' }, { ...c, CIAction: 'verify-base-and-revision' }];
      await page.reload();
      let french = '';
      for (const button of await page.locator('#map button').all()) {
        await button.click();
        french += await page.locator('#stories').innerText();
      }
      for (const label of ['Tête publiée', 'SHA testé', 'Base testée', 'Réconcilier les révisions', 'Vérifier les deux têtes', 'Vérifier la révision testée']) {
        assert.ok(french.includes(label), label);
      }
      const tasks = [
        { id:'T1', label:'Import', status:'done' },
        { id:'T2', label:'Inspect', status:'blocked', dependsOn:['T1'] },
        { id:'T3', label:'Publish', status:'decision', dependsOn:['T1'] },
        { id:'T4', label:'Build', status:'running' },
        { id:'T5', label:'Design', status:'pending' }
      ];
      const active = { ...a, Session:'running', Decision:null, DependsOn:['B'], Branch:'topic',
        Worktree:'shop',PullRequest:'#73',Evidence:'file:///report.md', History:[{type:'cycle.started',revision:candidate,cycle:'001',tasks,
          outcome:'Faster checkout',ticket:'ABC-12',branch:'old',timestamp:time,commits:[tested]},
          {type:'phase.changed',phase:'implementation',message:'Implement cart',cycle:'001',revision:candidate,timestamp:time}] };
      const plan = [{runId:'run',story:'B',outcome:'Inventory'}, {runId:'other',story:'B',cancelled:true}];
      const data = { Plan:plan, Stories:[active], Subjects:{[candidate]:'Add cart',[tested]:'Prepare cart'}, Alerts:['run/A: file:///report.md','Other warning'] };
      await page.evaluate(snapshot=>window.iaflowUpdate(snapshot),data);
      assert.equal(await page.locator('#map button').count(),3);
      await page.locator('#map svg path').waitFor({state:'attached',timeout:2000});
      assert.equal(await page.locator('#map svg path').count(),1);
      assert.match(await page.locator('#map').innerText(),/Non commencée[\s\S]*En cours[\s\S]*Annulée/);
      assert.equal(await page.locator('#attention').innerText(),'Other warning');
      await page.locator('#map button').filter({hasText:'Faster checkout'}).click();
      assert.equal(await page.locator('#story-title').innerText(),'Faster checkout');
      assert.equal(await page.locator('#stories .node').count(),5);
      for (const [id,label] of Object.entries({T1:'Terminée',T2:'Bloquée',T3:'En attente de décision',T4:'En cours',T5:'Non commencée'})) {
        assert.equal(await page.locator('#stories .node').filter({has:page.getByText(id,{exact:true})}).locator('.badge').innerText(),label);
      }
      await page.locator('#stories svg path').first().waitFor({state:'attached',timeout:2000});
      assert.equal(await page.locator('#stories svg path').count(),2);
      assert.match(await page.locator('#stories').innerText(),/ABC-12[\s\S]*Bloquée[\s\S]*En attente de décision/);
      await page.locator('#stories summary').first().click();
      for (const value of ['file:///report.md','Add cart','Prepare cart','old, topic','shop','#73','Implement cart']) assert.ok((await page.locator('#stories').innerText()).includes(value));
      assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth <= innerWidth),true);
      await page.locator('#stories summary').last().click();
      assert.match(await page.locator('#stories ol').innerText(),/Implement cart[\s\S]*cycle.started/);
      const formatted=await page.evaluate(t=>new Date(t).toLocaleString('fr'),time);
      assert.ok((await page.locator('#stories dl').first().innerText()).includes(formatted));
      await page.locator('#back').click();
      assert.equal(await page.locator('#map button:focus').count(),1);
      await page.locator('#map button').filter({hasText:'Inventory'}).click();
      await page.evaluate(snapshot=>window.iaflowUpdate(snapshot),{...data,Stories:[{...active,Session:'completed'}]});
      assert.equal(await page.locator('#story-title').innerText(),'Inventory');
      assert.match(await page.locator('#map').innerText(),/Révisions à vérifier/);
      await page.evaluate(snapshot=>window.iaflowUpdate(snapshot),{...data,Stories:[{...active,Session:'completed',Integration:'verified'}]});
      assert.doesNotMatch(await page.locator('#map').innerText(),/Terminée/);
      const merged={...active,Session:'completed',RemoteSHA:candidate,CIAction:'',Integration:'verified',History:active.History.map(e=>({...e,tasks:e.tasks?.map(task=>({...task,status:'done'}))}))};
      await page.evaluate(snapshot=>window.iaflowUpdate(snapshot),{...data,Stories:[merged]});
      assert.match(await page.locator('#map').innerText(),/Terminée/);
      const conflict={...merged,Integration:'pending',GitHubPulls:[1],PullRequest:'',DependsOn:['missing']};
      const cached={...data,Stories:[conflict],Delivery:{
        Head:candidate,Repository:'demo/example',Pulls:[{Number:1,Integration:'verified',State:'merged'}]}};
      await page.evaluate(snapshot=>window.iaflowUpdate(snapshot),cached);
      assert.doesNotMatch(await page.locator('#map').innerText(),/Terminée/);
      await page.evaluate(snapshot=>window.iaflowUpdate(snapshot),{...cached,Stories:[{...conflict,LocalSHA:'unknown'}]});
      await page.locator('#map button').filter({hasText:'Faster checkout'}).click();
      await page.locator('#stories summary').first().click();
      assert.equal(await page.locator('#stories h4 + p').first().innerText(),'Inconnu');
      await page.locator('#map button').filter({has:page.getByText('missing',{exact:true})}).click();
      assert.match(await page.locator('#stories').innerText(),/sans plan ni historique/);
      await page.evaluate(snapshot=>window.iaflowUpdate(snapshot),{...data,Stories:[{...active,Cycle:'002',Phase:'story.cancelled'}]});
      await page.locator('#map button').filter({hasText:'Faster checkout'}).click();
      assert.match(await page.locator('#stories').innerText(),/Annulée/);
      assert.equal(await page.locator('#stories .node').count(),0);
      const local={...merged,Integration:'unknown',Verdict:'PASS WITH RESERVATIONS',VerdictCycle:'001',
        VerdictRevision:candidate,Planned:5,Completed:5,CIAction:'',PullRequest:'',History:[]};
      const included={...local,Story:'B',Integration:'rebased',Inclusion:{Ref:'origin/main',Tip:tested,Commit:candidate,Kind:'ancestor'}};
      const stale={...local,Story:'C',VerdictRevision:tested};
      const denied={...included,Story:'D',Verdict:'NO GO'};
      await update([local,included,stale,denied]);
      assert.deepEqual(await page.locator('#metrics b').allTextContents(),['3','0','0','0']);
      await page.locator('#filter').selectOption({label:'Prête pour intégration'});
      assert.match(await page.locator('#map').innerText(),/Contrôles locaux terminés/);
      assert.match(await page.locator('#stories .why').innerText(),/intégration non confirmée/);
      await page.locator('#filter').selectOption({label:'Terminée'});
      assert.match(await page.locator('#stories .why').innerText(),/origin\/main/);
      await page.locator('#filter').selectOption({label:'À vérifier'});
      assert.match(await page.locator('#map').innerText(),/5\/5 · Aucun verdict positif à jour/);
      assert.match(await page.locator('#map').innerText(),/Verdict NO GO/);
      await page.locator('#filter').selectOption({label:'Session terminée'});
      assert.equal(await page.locator('#map button').count(),1);
      assert.match(await page.locator('#stories .why').innerText(),/ni intégration vérifiée/);
      await page.locator('#filter').selectOption({index:0});
      await update([{...local,Completed:2,Integration:'merged'}, {...local,Story:'B',Integration:'merged',PullRequest:'#73'},
        {...local,Story:'C',Planned:0,Completed:0}, {...local,Story:'D',CI:'blocked'}]);
      assert.deepEqual(await page.locator('#metrics b').allTextContents(),['4','0','0','0']);
      assert.match(await page.locator('#map .incomplete-node').innerText(),/2\/5/);
      assert.match(await page.locator('#map .integration-node').innerText(),/Fusion consignée · #73/);
      assert.match(await page.locator('#map .ci-node').innerText(),/CI à vérifier/);
      await page.locator('#filter').selectOption({label:'État indéterminé'});
      assert.equal(await page.locator('#map button').count(),1);
      assert.match(await page.locator('#map').innerText(),/nombre de tâches inconnu/);
      await page.locator('#filter').selectOption({index:0});
      await update([{...local,History:active.History},{...local,Story:'B',CI:'failed'}]);
      assert.match(await page.locator('#map').innerText(),/Tâches inachevées · T2, T3, T4, T5/);
      assert.match(await page.locator('#map').innerText(),/Vérifier la CI · failed/);
      assert.equal(await page.locator('#map .ready-node').count(),0);
      const end={type:'session.completed',cycle:'001',revision:candidate,eventId:'end'};
      const finished={...local,History:[end],Verdict:'unknown',LastCI:null,RemoteSHA:'',TargetBranch:'',DependsOn:[]};
      const next={...active,Story:'B',RunID:'next',DependsOn:[],CIAction:'',History:[
        {type:'cycle.started',eventId:'start',cycle:'001',revision:tested}]};
      const track=async(tracking,source=finished,destination=next)=>page.evaluate(
        x=>window.iaflowUpdate(x),{...initial,Stories:[source,destination],
          Plan:[{runId:'run',story:'A',tracking:{after:'end',...tracking}}]});
      await track({local:true});
      assert.equal(await page.locator('#map .local-node').count(),1);
      assert.deepEqual(await page.locator('#metrics b').allTextContents(),['0','0','0','0']);
      for (const change of [{Completed:2},{PullRequest:'7'},{CI:'failed'},{Verdict:'NO GO'},
        {Release:'v1'},{Environment:'prod'},{RemoteSHA:candidate},{History:[end,{...end,eventId:'later'}]}]) {
        await track({local:true},{...finished,...change});
        assert.equal(await page.locator('#map .local-node').count(),0);
      }
      const link={runId:'next',story:'B',start:'start'};
      await track({...link,start:'missing'});
      assert.equal(await page.locator('#map .transferred-node').count(),0);
      await track(link);
      await page.locator('#filter').selectOption({label:'Repris ailleurs'});
      await page.getByRole('button',{name:/Voir la reprise/}).click();
      assert.match(await page.locator('#stories').innerText(),/next \/ B/);
      assert.equal(await page.locator('#story-title:focus').count(),1);
      await track(link,{...finished,Decision:a.Decision});
      assert.deepEqual(await page.locator('#metrics b').allTextContents(),['0','1','0','0']);
      const source={...finished,History:[{...next.History[0],revision:candidate,sequence:1},
        {...end,causationId:'start',sequence:2,timestamp:time}]};
      const follow={...next,RunID:'run',History:[{...next.History[0],revision:candidate,
        eventId:'end/followup',causationId:'end',sequence:3,timestamp:time}]};
      await update([source,follow]);
      assert.equal(await page.locator('#map .transferred-node').count(),1);
      for (const [change,status] of [[{Completed:1},'incomplete'],[{LocalSHA:tested},'heads'],
        [{Verdict:'NO GO'},'negative'],[{CI:'failed'},'ci']]) {
        await update([{...source,...change},follow]);
        await page.locator('#map .'+status+'-node').click({timeout:2000});
        assert.equal(await page.getByRole('button',{name:/Voir la reprise/}).count(),1);
        assert.equal(await page.locator('#metrics b').first().innerText(),'1');
      }
      for (const change of [{causationId:'wrong'},{sequence:4},{timestamp:'2026-01-16T12:05:00Z'}]) {
        await update([source,{...follow,History:[{...follow.History[0],...change}]}]);
        assert.equal(await page.locator('#map .transferred-node').count(),0);
      }
      await update([finished,follow]);
      assert.equal(await page.locator('#map .transferred-node').count(),0);
      await update([source,{...follow,History:[{...next.History[0],eventId:'old'},...follow.History]}]);
      assert.equal(await page.locator('#map .transferred-node').count(),0);
      await page.evaluate(x=>window.iaflowUpdate(x),{...initial,Stories:[
        {...finished,History:[{...end,type:'cycle.started',eventId:'first'},end]},
        {...finished,Story:'B',History:[{...end,type:'cycle.started',eventId:'second'},{...end,eventId:'other'}]}],
        Plan:[{runId:'run',story:'A',tracking:{after:'end',runId:'run',story:'B',start:'second'}},
          {runId:'run',story:'B',tracking:{after:'other',runId:'run',story:'A',start:'first'}}]});
      assert.equal(await page.locator('#map .transferred-node').count(),0);
      assert.equal(await page.locator('#map .ended-node').count(),2);
      const confirmed={...finished,PullRequest:'7',Integration:'merged',
        Inclusion:{...included.Inclusion,Kind:'verified-pr'}};
      await update([{...confirmed,CIAction:'rerun-ci'}]);
      assert.equal(await page.locator('#map .ci-node').count(),1);
      assert.equal(await page.locator('#metrics b').first().innerText(),'1');
      await update([confirmed,{...confirmed,Story:'B',Completed:1},c,d,
        {...d,Story:'E',Wait:{phase:'wait.external',message:'Wait'}}]);
      assert.equal(await page.locator('#map .integrated-node').count(),1);
      assert.match(await page.locator('#map .incomplete-node').innerText(),/Intégration confirmée · PR #7/);
      assert.deepEqual(await page.locator('#metrics b').allTextContents(),['1','1','1','1']);
      const queue=page.locator('#metrics button').first();
      await queue.focus();
      await page.keyboard.press('Enter');
      assert.equal(await page.locator('#map button').count(),1);
      assert.equal(await queue.getAttribute('aria-pressed'),'true');
      assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth <= innerWidth),true);
      await queue.click();
      assert.equal(await page.locator('#map button').count(),5);
      const workspace = async (changes={},stories=[included],Plan=[]) => {
        await page.evaluate(snapshot=>window.iaflowUpdate(snapshot),{...initial,Stories:stories,Plan,Heartbeat:new Date().toISOString(),
          Workspace:{Target:'origin/main',Checked:true,Uncommitted:0,...changes}});
        return page.locator('#workflow').innerText();
      };
      assert.match(await workspace({Uncommitted:2}),/Workflow ouvert[\s\S]*Fichiers à commiter · 2/);
      assert.match(await workspace({Pending:['feature/test']}),/À intégrer · feature\/test/);
      assert.match(await workspace({Checked:false}),/Vérification Git incomplète/);
      // Reproduce the historical summaries without importing a private journal.
      const ubuntu='test (ubuntu-latest) completed success';
      const windows='test (windows-latest) completed success';
      const summaries=[
        'Linux and Windows passed','main passed on Linux and Windows','main and tag passed',
        ubuntu+' / '+windows+' / release completed skipped',
        ubuntu+' / '+windows+' / release completed success',
        windows+' / '+ubuntu+' / release completed success'
      ];
      const legacy={...included,Story:'Legacy',DependsOn:[],CI:summaries[0],LastCI:null,CIFreshness:'',Verdict:'unknown'};
      const historicalRows=summaries.map((CI,i)=>({...legacy,Story:'Old'+i,CI,
        Inclusion:{...legacy.Inclusion,Kind:i%2?'same-tree':'ancestor'}}));
      assert.match(await workspace({},historicalRows),/Workflow terminé/);
      assert.equal(await page.locator('#map .done-node').count(),summaries.length);
      assert.equal(await page.locator('#metrics b').first().innerText(),'0');
      await page.locator('#map .done-node').first().click();
      assert.ok((await page.locator('#stories').innerText()).includes(summaries[0]));
      const conflicts=[
        {Inclusion:null,Integration:'unknown',Verdict:'GO'},
        {Inclusion:{...legacy.Inclusion,Kind:'component'}},
        {Inclusion:confirmed.Inclusion,Integration:'merged',PullRequest:'7'},
        {CIAction:'rerun-ci'},{LastCI:{ci:'FAILED',revision:candidate,timestamp:time}},
        {CIFreshness:'stale'},{CI:'failed'},{CI:summaries[0]+' '},{CI:summaries[0]+' / failed'},
        {CI:ubuntu+' / '+windows+' / release completed failure'}
      ].map((change,i)=>({...legacy,Story:'Check'+i,...change}));
      assert.match(await workspace({},conflicts),/Workflow ouvert/);
      assert.equal(await page.locator('#map .ci-node').count(),conflicts.length);
      assert.equal(await page.locator('#metrics b').first().innerText(),String(conflicts.length));
      await workspace({},[{...legacy,Completed:1},{...legacy,Story:'Denied',Verdict:'NO GO'}]);
      assert.equal(await page.locator('#map .incomplete-node').count(),1);
      assert.equal(await page.locator('#map .negative-node').count(),1);
      assert.match(await workspace({},[included,local]),/Stories ouvertes · 1/);
      const localPlan=[{runId:'run',story:'A',tracking:{after:'end',local:true}}];
      assert.match(await workspace({},[finished],localPlan),/Stories ouvertes · 1/);
      assert.equal(await page.locator('#map .local-node').count(),1);
      const destination={...included,RunID:'next',History:next.History};
      const transferPlan=[{runId:'run',story:'A',tracking:{after:'end',...link}}];
      assert.match(await workspace({},[finished,destination],transferPlan),/Stories ouvertes · 1/);
      assert.equal(await page.locator('#map .transferred-node').count(),1);
      assert.match(await workspace({},[confirmed,destination],transferPlan),/Workflow terminé/);
      const Mission={type:'planning',scope:'Cart <img src=x>',expected:'Plan v2'};
      const Result={status:'completed',after:'progress',completed:0,planned:0,taskFree:true};
      const start={...end,type:'cycle.started',eventId:'progress',mission:Mission,outcome:'Faster checkout'};
      const planned={...finished,Mission,Result,Completed:0,Planned:0,Evidence:'',History:[
        start,{...end,result:Result,evidence:'plan.md'},{...end,type:'delivery.updated',eventId:'later',evidence:'later.md'}]};
      assert.match(await workspace({},[planned]),/Workflow ouvert/);
      assert.equal(await page.locator('#map .ready-node, #map .done-node').count(),0);
      assert.equal(await page.locator('#story-title').innerText(),'Faster checkout');
      const card=page.locator('#stories');
      for (const value of ['planning','Cart <img src=x>','Plan v2','completed','progress','0 / 0','Sans tâche','plan.md'])
        assert.ok((await card.innerText()).includes(value),value);
      assert.doesNotMatch(await card.innerText(),/Justificatif absent|later\.md/);
      assert.equal(await page.locator('img').count(),0);
      const inventory={tasks:[
        ...['design','code','test'].map(id=>({id,label:id+' ready',status:'done'})),
        {id:'review',label:'Inspect',status:'deferred',reason:'After <img src=x>'},
        {id:'deploy',label:'Deploy',status:'blocked',dependsOn:['review']}
      ]};
      const scoped={...a,Mission,Inventory:inventory,Dispositions:{deferred:1},Completed:3,Planned:5,
        History:[{...start,inventory},a.Decision]};
      const displayOnly=[{runId:'run',story:'A',tasks:[{id:'noise',label:'Plan only',status:'done'}]}];
      assert.match(await workspace({},[scoped],displayOnly),/Workflow ouvert/);
      await page.locator('#map .human-node').press('Enter',{timeout:2000});
      assert.equal(await page.locator('#story-title:focus').count(),1);
      assert.equal(await card.locator('.node').count(),5);
      assert.equal(await card.locator('.done-node').count(),3);
      assert.match(await card.innerText(),/Choose a reviewer\?/);
      assert.match(await card.innerText(),/3 \/ 5/);
      assert.doesNotMatch(await card.innerText(),/5 \/ 5|Plan only/);
      assert.match(await card.locator('.deferred-node').innerText(),/Différée[\s\S]*After <img src=x>/);
      assert.match(await card.locator('.blocked-node').innerText(),/Bloquée/);
      assert.match((await card.locator('dl').allInnerTexts()).join(' '),/Différée · 1/);
      const moved={tasks:[
        ...inventory.tasks.slice(0,3),
        {id:'review',label:'Inspect',status:'transferred',reason:'New owner',transfer:{story:'QA',cycle:'002',id:'review'}},
        {id:'deploy',label:'Deploy',status:'cancelled',reason:'Scope changed'}
      ]};
      await workspace({},[{...scoped,Session:'running',Decision:null,Inventory:moved,Dispositions:{transferred:1,cancelled:1},
        History:[{...start,inventory},{...start,type:'task.updated',inventory:moved}]}]);
      assert.match(await card.locator('.transferred-node').innerText(),/Transférée[\s\S]*QA \/ 002 \/ review/);
      assert.match(await card.locator('.cancelled-node').innerText(),/Annulée[\s\S]*Scope changed/);
      assert.match(await card.innerText(),/Transférée · 1[\s\S]*Annulée · 1/);
      await card.locator('summary').last().press('Enter');
      assert.match(await card.locator('ol').innerText(),/task.updated · 3 \/ 5[\s\S]*QA \/ 002 \/ review[\s\S]*Différée/);
      assert.equal(await page.locator('img').count(),0);
      assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth <= innerWidth),true);
      await card.locator('summary').last().press('Enter');
      const privateTasks=[{runId:'run',story:'A',tasks:[{id:'noise',label:'Plan only',status:'blocked'}]}];
      assert.match(await workspace({},[confirmed],privateTasks),/Workflow terminé/);
      assert.match(await card.innerText(),/Issu du plan privé[\s\S]*Plan only[\s\S]*5 \/ 5/);
      const counted={...finished,Mission,Result:{status:'completed',after:'progress',completed:5,planned:5}};
      assert.match(await workspace({},[counted]),/Workflow ouvert/);
      assert.equal(await page.locator('#map .ended-node').count(),1);
      const partial={...confirmed,Mission,Completed:1,Planned:2,Result:{status:'partial',after:'progress',
        completed:1,planned:2,remaining:'Inspect cart',owner:'Ops',resume:'CI passes'}};
      partial.History=[start,{...end,result:partial.Result,evidence:'draft.md'}];
      await workspace({},[partial]);
      assert.match(await card.innerText(),/partial[\s\S]*Inspect cart[\s\S]*Ops[\s\S]*CI passes/);
      assert.equal(await page.locator('#map .incomplete-node').count(),0);
      const target={...link,cycle:'001',revision:tested};
      const activeTarget={...destination,Revision:tested};
      for (const status of ['partial','suspended','transferred','cancelled','failed','superseded']) {
        const result={...partial.Result,status,completed:2};
        if (['transferred','superseded'].includes(status)) result.destination=target;
        const closed={...partial,Completed:2,Result:result,History:[start,{...end,result,evidence:'draft.md'}]};
        assert.match(await workspace({},[closed]),/Workflow ouvert/);
        assert.equal(await page.locator('#map .integrated-node, #map .ready-node, #map .done-node').count(),0);
        assert.ok((await card.innerText()).includes(status));
      }
      await workspace({},[{...partial,Decision:a.Decision},{...partial,Story:'W',Wait:d.Wait}]);
      assert.deepEqual(await page.locator('#metrics b').allTextContents(),['0','1','0','1']);
      const handoff={...partial,Result:{...partial.Result,status:'transferred',destination:target}};
      handoff.History=[start,{...end,result:handoff.Result,evidence:'draft.md'}];
      assert.match(await workspace({},[{...partial,Phase:'story.cancelled',Result:{...partial.Result,status:'cancelled'}}]),/Workflow terminé/);
      await workspace({},[handoff,destination]);
      assert.equal(await page.locator('#map .transferred-node').count(),0);
      assert.match(await workspace({},[handoff,activeTarget]),/Workflow ouvert/);
      await page.locator('#map .transferred-node').press('Enter',{timeout:2000});
      assert.ok((await card.innerText()).includes(tested));
      assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth <= innerWidth),true);
      await page.getByRole('button',{name:/Voir la reprise/}).press('Enter',{timeout:2000});
      assert.equal(await page.locator('#story-title:focus').count(),1);
      assert.match(await card.innerText(),/next \/ B/);
      await workspace({},[handoff,{...destination,History:[{...next.History[0],revision:candidate}]}]);
      assert.equal(await page.locator('#map .transferred-node').count(),0);
      await workspace({},[{...included,BalanceWarning:'Ambiguous legacy closure'}]);
      assert.match(await card.innerText(),/Ambiguous legacy closure/);
      assert.equal(await page.locator('#attention').innerText(),'');
      assert.equal(await page.locator('#reconciliation').isVisible(),false);
      const provider={...planned,RunID:'design',Story:'Plan',Integration:'verified',Inclusion:confirmed.Inclusion};
      const dependency={RunID:'design',Story:'Plan',Cycle:provider.Cycle,Revision:provider.Revision};
      const gap={Code:'review',Class:'investigation',Owner:'Maintainer',Evidence:'receipt <img src=x>',Next:'Inspect review'};
      const consumer={...partial,DependsOn:['Plan'],LinkedDependencies:{Plan:dependency},Corrections:['link-1'],Gaps:[gap]};
      const report={From:time,To:'2026-01-19T10:00:00Z',Stories:3,Closures:2,Partial:1,Gaps:2,Recurrences:0};
      const decision={...story('Choice'),Gaps:[{...gap,Class:'human',Code:'decision'}]};
      await page.evaluate(snapshot=>window.iaflowUpdate(snapshot),{...initial,Stories:[consumer,provider,decision],Reconciliation:report});
      assert.equal(await page.locator('#map button').count(),3);
      await page.locator('#filter').selectOption({label:'Écarts de suivi'});
      assert.equal(await page.locator('#map button').count(),2);
      await page.locator('#map button').first().press('Enter');
      for (const value of ['partial','Inspect cart','Intégration consignée','merged','Dépend de · Plan',
        'Analyse par l’agent',gap.Code,gap.Owner,gap.Evidence,gap.Next,'1 / 2','link-1','Cycle '+dependency.Cycle+' · '+dependency.Revision])
        assert.ok((await card.innerText()).includes(value),value);
      assert.equal(await page.locator('img').count(),0);
      assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth <= innerWidth),true);
      await page.getByRole('button',{name:'Voir la dépendance · design / Plan'}).press('Enter',{timeout:2000});
      assert.equal(await page.locator('#story-title:focus').count(),1);
      assert.match(await card.innerText(),/design \/ Plan[\s\S]*planning[\s\S]*completed[\s\S]*verified/);
      await page.locator('#filter').selectOption({label:'En cours'});
      assert.equal(await page.locator('#map button').count(),0);
      assert.deepEqual(await page.locator('#reconciliation dd').allTextContents(),['3','2','1','2','0']);
      for (const stamp of [report.From,report.To]) assert.ok((await page.locator('#reconciliation').innerText()).includes(stamp));
      assert.equal(await page.locator('#metrics b').nth(1).innerText(),'1');
      await page.locator('#jump').press('Enter');
      assert.match(await page.locator('#attention:focus').innerText(),/Choose a reviewer\?/);
      await page.locator('#filter').selectOption({index:0});
      await workspace({},[consumer,{...provider,Revision:tested}]);
      assert.equal(await page.locator('#map button').count(),3);
      assert.equal(await page.getByRole('button',{name:/Voir la dépendance/}).count(),0);
      const oldCounts={...confirmed,Completed:1,Gaps:[{...gap,Class:'deterministic',Code:'balance',Next:'Check counts'}]};
      await workspace({},[oldCounts]);
      assert.match(await card.innerText(),/balance · Correction déterministe[\s\S]*Check counts[\s\S]*1 \/ 5[\s\S]*merged/);
      assert.equal(await page.locator('#map .incomplete-node').count(),1);
      await workspace({},[{...confirmed,Corrections:['fix-1']}]);
      assert.match(await card.innerText(),/Corrections actives[\s\S]*fix-1/);
      assert.match(await card.innerText(),/5 \/ 5/);
      assert.doesNotMatch(await card.innerText(),/Correction déterministe/);
      assert.equal(await page.locator('#reconciliation').isVisible(),false);
      await workspace({},[included,local]);
      await page.locator('#filter').selectOption({label:'Terminée'});
      assert.match(await page.locator('#workflow').innerText(),/Workflow ouvert/);
      assert.match(await workspace(),/Workflow terminé/);
      await page.evaluate(()=>window.iaflowUpdate({...current,Delivery:{DefaultBranch:'main',Head:'abc',Repository:'demo/example',
        Pulls:[{Number:9,Target:'main',State:'open'}]}}));
      assert.match(await page.locator('#workflow').innerText(),/PR ouvertes.*#9/);
      assert.match(await workspace(),/Workflow terminé/);
      // A broken optional source must not silently remove outstanding work.
      const sourceUpdate=async extra=>{
        await page.evaluate(x=>window.iaflowUpdate(x),{...initial,Stories:[included],
          Heartbeat:new Date().toISOString(),Workspace:{Checked:true},...extra});
        return page.locator('#workflow').innerText();
      };
      for (const State of ['open','draft']) {
        const pull=Target=>sourceUpdate({Delivery:{DefaultBranch:'main',Head:candidate,Repository:'demo/example',
          Pulls:[{Number:9,Target,State}]}});
        for (const target of [undefined,null,'  ']) {
          const banner=await pull(target);
          assert.match(banner,/Workflow ouvert/);
          assert.match(banner,/Cible de PR manquante · #9/);
        }
        assert.match(await pull('main'),/PR ouvertes.*#9/);
        assert.match(await pull('other'),/Workflow terminé/);
      }
      for (const [file,valid] of [
        ['plan.json',{Plan:[{runId:'run',story:'pending'}]}],
        ['delivery.json',{Delivery:{DefaultBranch:'main',Head:candidate,Repository:'demo/example',
          Pulls:[{Number:9,Target:'main',State:'open'}]}}]
      ]) {
        assert.match(await sourceUpdate(valid),/Workflow ouvert/);
        const broken=await sourceUpdate({UnavailableSources:[file]});
        assert.match(broken,/Workflow ouvert/);
        assert.ok(broken.includes(file));
        assert.match(await sourceUpdate(valid),/Workflow ouvert/);
        assert.match(await sourceUpdate({}),/Workflow terminé/);
      }
      assert.match(await sourceUpdate({UnavailableSources:['plan.json','delivery.json']}),/plan\.json.*delivery\.json/);
      assert.match(await sourceUpdate({}),/Workflow terminé/);
      await page.evaluate(()=>{failed=true; health()});
      assert.match(await page.locator('#workflow').innerText(),/Workflow ouvert/);
      assert.match(await workspace(),/Workflow terminé/);
      await page.evaluate(()=>window.iaflowUpdate({...current,Heartbeat:'2001-01-01T00:00:00Z'}));
      assert.match(await page.locator('#workflow').innerText(),/Workflow ouvert/);
      assert.deepEqual(errors, []);
      await page.close();
    }
  } finally {
    await browser.close();
  }
});
