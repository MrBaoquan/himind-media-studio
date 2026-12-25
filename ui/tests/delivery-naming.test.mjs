import test from 'node:test';
import assert from 'node:assert/strict';
import {candidateLabel, filenameProblem, suggestedEdition, suggestedWorkTitle, namingProblem} from '../src/utils/delivery-candidate.ts';
test('human labels follow the same video across revisions without identifiers',()=>{
 const a={artifact_id:'video-artifact-1797605249179383200',title:'video-artifact-1797605249179383200.mp4',path:'video-artifact-1797605249179383200.mp4',lineage:{timeline_revision:2}};
 assert.equal(candidateLabel(a),'成片 · 第2版');
 assert.equal(candidateLabel({...a,display_name:'俯卧抓后腿 · 多人版'}),'俯卧抓后腿 · 多人版');
 assert.equal(candidateLabel({...a,title:'课堂版.mp4'}),'课堂版 · 第2版');
});
test('only calendar suffixes can be omitted from the suggested work title',()=>{
 for (const [name,expected] of [['站立控腰训练1213','站立控腰训练'],['秋日-20261219','秋日'],['列车12306','列车12306'],['合肥2026','合肥2026'],['冬日0231','冬日0231'],['1213','1213']]) assert.equal(suggestedWorkTitle(name),expected);
});
test('names reject invalid paths, devices and excessive length, edition can be blank',()=>{
 for(const s of ['','con','PRN.txt','a:b','../clip','LPT1.mp4','a.mp4','x'.repeat(51)]) assert.ok(namingProblem(s,50));
 assert.equal(namingProblem('多人展示版',24,true),'');
 assert.equal(namingProblem('',24,true),'');
});
test('once-only names and imported editions are safe and meaningful',()=>{
 assert.equal(filenameProblem(''),'');
 assert.equal(filenameProblem('多人版.mp4'),'');
 for (const text of ['.mp4','x.mp4.mp4','bad/path','CON.mp4','..','   ']) assert.ok(filenameProblem(text));
 assert.equal(suggestedEdition('素材/俯卧抓后腿-多人版.mp4','俯卧抓后腿'),'多人版');
 assert.equal(suggestedEdition('合肥-20261219.mp4','合肥'),'');
 assert.equal(suggestedEdition('other.mp4','俯卧抓后腿'),'');
});
