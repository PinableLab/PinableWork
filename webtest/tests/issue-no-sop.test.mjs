import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

// A requirement created with 不使用 LOOP has no LOOP to trigger: the list and
// the drawer route it to a conversation, and a LOOP is only run once the user
// explicitly picks one.
test('no-LOOP requirements go to the chat and run a LOOP only when one is picked', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const out = JSON.parse(app.evaluate(`
    var pid=state.projectFilter||state.data.projects[0].id;
    var noSOPIssue={id:'iss-nosop',projectId:pid,number:61,kind:'requirement',source:'local',status:'backlog',title:'不走 LOOP',sopMode:'none',automationState:'ignored'};
    state.data.issues=[noSOPIssue];state.data.tasks=[];state.data.runs=[];
    JSON.stringify({sop:issueSOPLabel(noSOPIssue),fallback:defaultSOPForIssue(noSOPIssue),actions:issueActionButtons(noSOPIssue),trigger:triggerSOPButton(noSOPIssue),pane:sopPane(noSOPIssue,{issue:noSOPIssue,run:null,requirement:null})});
  `));
  assert.equal(out.sop, '不使用 LOOP');
  assert.equal(out.fallback, '', 'no project LOOP is filled in');
  assert.match(out.actions, /data-chat-issue="iss-nosop"[^>]*>去对话/);
  assert.doesNotMatch(out.actions, /data-trigger-issue/);
  assert.match(out.trigger, /data-chat-issue="iss-nosop"/);
  assert.match(out.pane, /这条需求不走 LOOP/);
  assert.match(out.pane, /data-no-sop-workflow/);

  const claimed = JSON.parse(app.evaluate(`
    var claimedIssue={...noSOPIssue,desktopClaim:{runnerId:'runner-mars',runnerName:'Mars',claimedAt:'2026-12-09T10:00:00Z',deliveryState:'awaiting_acceptance',status:'running'}};
    JSON.stringify({actions:issueActionButtons(claimedIssue),stage:issueCurrentStage(claimedIssue),pane:noSOPPaneHTML(claimedIssue)});
  `));
  assert.match(claimed.actions,/Desktop 已接取/);
  assert.doesNotMatch(claimed.actions,/data-chat-issue/);
  assert.match(claimed.stage.label,/待验收/);
  assert.match(claimed.pane,/Mars.*runner-mars.*接取时间/s);

  const $ = (s) => app.document.querySelector(s);
  await app.evaluate(`triggerIssue('iss-nosop')`);
  await settle(2);
  assert.ok(!app.router.calls.some((c) => c.path.endsWith('/dispatch')), 'triggering without a picked LOOP does not dispatch');
  assert.match($('#toastContainer').textContent, /请先选择要运行的 LOOP/);

  app.evaluate(`state.issueDetailData={issue:state.data.issues[0],run:null,requirement:null};state.issueDetailTab='sop';renderIssueDetailTab()`);
  const workflowId = $('[data-no-sop-workflow]').value;
  assert.ok(workflowId);
  app.router.post('/api/issues/iss-nosop/dispatch', (call) => ({ status: 201, body: { id: 'task-nosop', issueId: 'iss-nosop', workflowId: call.body.workflowId } }));
  $('[data-no-sop-run]').click();
  await settle(4);
  assert.match($('#confirmModal [data-workflow-readiness]').textContent, /Implement.*Review/s);
  assert.ok(!app.router.calls.some((c) => c.path.endsWith('/dispatch')), 'preflight waits for confirmation');
  $('#confirmOkBtn').click();
  await settle(4);
  const dispatch = app.router.calls.find((c) => c.path === '/api/issues/iss-nosop/dispatch');
  assert.equal(dispatch.body.workflowId, workflowId);
  const issue = JSON.parse(app.evaluate(`JSON.stringify(noSOPIssue)`));
  assert.equal(issue.sopMode, '');
  assert.equal(issue.workflowId, workflowId);

  app.evaluate(`switchView('issues');openIssueInChatById('missing')`);
  assert.match($('#toastContainer').textContent, /未找到工作项/);
  app.evaluate(`state.data.issues=[noSOPIssue];openIssueInChatById('iss-nosop')`);
  assert.equal(app.evaluate(`activeViewName()`), 'collaboration');
});

test('a failed Desktop delivery opens its failure status instead of showing claimed or offering a new dispatch', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const inspect = (deliveryState) => JSON.parse(app.evaluate(`
    var pid=state.projectFilter||state.data.projects[0].id;
    var issue={id:'iss-failed',projectId:pid,conversationSessionId:'existing-session',sopMode:'none',status:'backlog',desktopClaim:{runnerId:'runner-mars',runnerName:'Mars',claimedAt:'2026-12-09T10:00:00Z',deliveryState:${JSON.stringify(deliveryState)},status:'failed'}};
    JSON.stringify({actions:issueActionButtons(issue),trigger:triggerSOPButton(issue),pane:sopPane(issue,{run:null}),stage:issueCurrentStage(issue)});
  `));
  const failed = inspect('failed');
  assert.match(failed.actions, /data-open-issue="iss-failed" data-dtab="sop">查看失败/);
  assert.match(failed.trigger, /Desktop · 失败/);
  assert.doesNotMatch(failed.actions + failed.trigger + failed.pane, /Desktop 已接取|data-chat-issue|data-dispatch-issue/);
  assert.match(failed.pane, /重试原交付.*不会自动重新派发/);
  assert.equal(failed.stage.key, 'failed');
  const archived = inspect('archived');
  assert.match(archived.actions, /查看状态/);
  assert.match(archived.pane, /Desktop · 已归档/);
  assert.doesNotMatch(archived.pane, /重试原交付/);
});
