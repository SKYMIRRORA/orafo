import { teamTaskEvidence } from '@/lib/orafo/project-team-creative';
import type { TeamItem } from '@/lib/orafo/project-collaboration';

/** Read-only facts from the original objects; no combined completion state. */
export function ProjectTaskEvidence({ item }: { item: TeamItem }) {
  const evidence = teamTaskEvidence(item);
  return <section className="pc-submission" aria-label="事项完成依据">
    <h4>这一步的完成依据</h4>
    <dl className="pc-facts">{[['原执行', evidence.execution], ['正式成果', evidence.submission], ['局部审核', evidence.review], ['作品使用', evidence.usage]].map(([label, value]) => <div key={label}><dt>{label}</dt><dd>{value}</dd></div>)}</dl>
    {evidence.blockers.map((value, index) => <p className="pc-muted" key={index}>{value}</p>)}
  </section>;
}
