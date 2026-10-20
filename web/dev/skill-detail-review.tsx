/** Offline visual fixture. Not a production entry or backend acceptance. */
import { useState } from 'react';
import { createRoot } from 'react-dom/client';
import SkillDetail from '../components/skill-detail';
import { skills, relatedSkills } from '../lib/studio';
import '../app/globals.css';

function Review() {
 const [skill, setSkill] = useState(() => skills.find(item => item.id === new URLSearchParams(location.search).get('skill')) ?? skills.find(item => item.id === 'hit-writer')!);
 const [starred, setStarred] = useState<string[]>([]);
 const [receipt, setReceipt] = useState('');
 return <div style={{padding:'16px', minHeight:'100vh', background:'#171717'}}>
  <SkillDetail key={skill.id} skill={skill} related={relatedSkills(skill, skills, 4)} starred={starred.includes(skill.id)} onBack={() => setSkill(skills[0])} onOpen={setSkill} onStar={() => setStarred(items => items.includes(skill.id) ? items.filter(id => id !== skill.id) : [...items, skill.id])} onUse={(_, idea) => setReceipt(`仅回调，未建项目：${skill.id}\n${idea ?? ''}`)} />
  <p style={{fontSize:12,color:'#8d9690',textAlign:'center',margin:'24px 0'}}>当前为界面预览，使用按钮仅演示，不创建项目。</p>
  <output aria-label="组件回调记录" style={{whiteSpace:'pre-wrap',overflowWrap:'anywhere',display:'block',color:'#bbb'}}>{receipt}</output>
 </div>;
}
document.body.style.overflow = 'auto';
createRoot(document.getElementById('root')!).render(<Review />);
