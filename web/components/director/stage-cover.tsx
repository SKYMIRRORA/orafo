import './hot-templates.css';

export function StageCover({ preset }: { preset: string }) {
 return <span className={`stage-cover is-${preset}`} aria-hidden="true"><i /><i /><i /><b /></span>;
}
