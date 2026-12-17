import { useState } from 'react';

function normalize(skill) {
  if (typeof skill === 'string') return { name: skill, weight: null, must_have: false };
  return {
    name: String(skill?.name || ''),
    weight: skill?.weight ?? null,
    must_have: Boolean(skill?.must_have),
  };
}

export default function SkillChips({
  skills = [],
  tone,
  max,
  emptyLabel = 'No skills listed',
  showWeight = false,
  className = '',
}) {
  const [expanded, setExpanded] = useState(false);
  const list = (Array.isArray(skills) ? skills : []).map(normalize).filter((skill) => skill.name);
  if (list.length === 0) {
    return <span className={`skills__empty ${className}`.trim()}>{emptyLabel}</span>;
  }

  const limit = max && !expanded ? max : list.length;
  const visible = list.slice(0, limit);
  const hiddenCount = list.length - visible.length;

  return (
    <div className={`skills ${className}`.trim()}>
      {visible.map((skill, index) => {
        const resolvedTone = tone || (skill.must_have ? 'must' : '');
        return (
          <span
            key={`${skill.name}-${index}`}
            className={`skill ${resolvedTone ? `skill--${resolvedTone}` : ''}`.trim()}
            title={
              [
                skill.must_have ? 'Must-have requirement' : null,
                showWeight && skill.weight !== null ? `Weight ${skill.weight}` : null,
              ]
                .filter(Boolean)
                .join(' · ') || undefined
            }
          >
            {tone === 'matched' ? <span className="skill__dot" aria-hidden="true" /> : null}
            {skill.name}
            {showWeight && skill.weight !== null ? (
              <span className="skill__weight">{skill.weight}</span>
            ) : null}
          </span>
        );
      })}
      {hiddenCount > 0 ? (
        <button
          type="button"
          className="skill skill--more"
          onClick={() => setExpanded(true)}
          aria-label={`Show ${hiddenCount} more skills`}
        >
          +{hiddenCount} more
        </button>
      ) : null}
      {expanded && max && list.length > max ? (
        <button
          type="button"
          className="skill skill--more"
          onClick={() => setExpanded(false)}
          aria-label="Show fewer skills"
        >
          Show less
        </button>
      ) : null}
    </div>
  );
}
