import { Fragment, useEffect, useMemo, useRef, useState } from 'react';
import { Link, useOutletContext } from 'react-router-dom';
import Avatar from '../components/Avatar';
import Button from '../components/Button';
import Card from '../components/Card';
import DecisionNoteModal from '../components/DecisionNoteModal';
import { DecisionBadge } from '../components/Badge';
import EmptyState from '../components/EmptyState';
import ErrorState from '../components/ErrorState';
import Icon from '../components/Icon';
import LiveIndicator from '../components/LiveIndicator';
import Pagination from '../components/Pagination';
import ScoreBar from '../components/ScoreBar';
import ScoreBreakdown from '../components/ScoreBreakdown';
import SearchInput from '../components/SearchInput';
import Skeleton from '../components/Skeleton';
import SkillChips from '../components/SkillChips';
import { DECISIONS, DECISION_LABELS } from '../utils/constants';
import { useApi } from '../hooks/useApi';
import { useDebounce } from '../hooks/useDebounce';
import { useLiveRefresh } from '../hooks/useLiveRefresh';
import { useToast } from '../hooks/useToast';
import { getJobStats } from '../services/analytics';
import { getApplication, getLeaderboard, setDecision } from '../services/applications';
import {
  candidateName,
  formatNumber,
  formatRelative,
  formatScore,
  titleCase,
} from '../utils/format';

const PAGE_SIZE = 10;
const LIVE_TYPES = [
  'STATS',
  'APPLICATION_SCORED',
  'TOP_CHANGED',
  'DECISION_CHANGED',
  'RESCORE_COMPLETED',
  'JOB_CLOSED',
];
const QUICK_DECISIONS = ['SHORTLISTED', 'HIRED', 'REJECTED', 'NEW'];

function csvEscape(value) {
  const text = value === null || value === undefined ? '' : String(value);
  return `"${text.replace(/"/g, '""')}"`;
}

function LeaderboardRow({
  item,
  job,
  revision,
  flash,
  selected,
  onToggleSelect,
  onDecision,
  decisionBusy,
}) {
  const [expanded, setExpanded] = useState(false);
  const applicationApi = useApi(
    ({ signal }) => getApplication(job.job_id, item.application_id, { signal }),
    [job.job_id, item.application_id, expanded, revision],
    { enabled: expanded },
  );
  const application = applicationApi.data;
  const locked = job.status === 'CLOSED';
  const busy = decisionBusy === item.application_id;

  const toggle = () => setExpanded((value) => !value);

  return (
    <Fragment>
      <tr
        className={`leaderboard-row ${item.knocked_out ? 'leaderboard-row--knocked' : ''} ${flash ? 'is-flash' : ''} ${expanded ? 'is-expanded' : ''}`.trim()}
        onClick={toggle}
        tabIndex={0}
        onKeyDown={(event) => {
          if (event.target !== event.currentTarget) return;
          if (event.key === 'Enter' || event.key === ' ') {
            event.preventDefault();
            toggle();
          }
        }}
      >
        <td className="leaderboard-row__rank">
          <div className="row" style={{ gap: 8, alignItems: 'center' }} onClick={(event) => event.stopPropagation()}>
            <input
              type="checkbox"
              checked={selected}
              onChange={() => onToggleSelect(item.application_id)}
              aria-label={`Select ${candidateName(item, job.blind_review)} for comparison`}
            />
            <span
              className={`rank-medal rank-medal--${item.rank <= 3 ? item.rank : 'plain'}`}
              title={`Rank ${item.rank}`}
            >
              {item.rank}
            </span>
          </div>
        </td>
        <td>
          <div className="candidate-cell">
            <Avatar
              name={item.name}
              hidden={job.blind_review || !item.name}
              className="candidate-cell__avatar"
            />
            <div className="candidate-cell__body">
              <div className="candidate-cell__name">
                {candidateName(item, job.blind_review)}
                {item.knocked_out ? (
                  <span className="badge badge--danger badge--dot">
                    <span className="badge__dot" /> Knocked out
                  </span>
                ) : null}
              </div>
              <div className="candidate-cell__meta">
                {item.years_experience} yrs experience · {titleCase(item.education)}
              </div>
            </div>
          </div>
        </td>
        <td className="leaderboard-row__score">
          <span className="board-score">{formatScore(item.score)}</span>
          <ScoreBar value={item.score || 0} showValue={false} size="sm" />
        </td>
        <td className="leaderboard-row__skills">
          <div className="board-skills">
            {item.matched_skills.slice(0, 2).map((skill) => (
              <span className="skill skill--matched" key={skill}>
                {skill}
              </span>
            ))}
            {item.missing_skills.length > 0 ? (
              <span
                className="skill skill--missing"
                title={`Missing: ${item.missing_skills.join(', ')}`}
              >
                {item.missing_skills.length} missing
              </span>
            ) : (
              <span className="skill skill--matched">
                <Icon name="check" size="sm" /> All matched
              </span>
            )}
          </div>
        </td>
        <td className="leaderboard-row__decision">
          <DecisionBadge value={item.decision} />
        </td>
        <td className="leaderboard-row__actions">
          <div className="board-actions" onClick={(event) => event.stopPropagation()}>
            <Button
              variant={item.decision === 'SHORTLISTED' ? 'success' : 'success-ghost'}
              size="sm"
              icon="check"
              disabled={locked || busy || item.decision === 'SHORTLISTED'}
              loading={busy}
              onClick={() => onDecision(item, 'SHORTLISTED')}
            >
              Shortlist
            </Button>
            <button
              type="button"
              className="btn btn--danger-ghost btn--sm btn--icon"
              onClick={() => onDecision(item, 'REJECTED')}
              disabled={locked || busy || item.decision === 'REJECTED'}
              aria-label={`Reject ${candidateName(item, job.blind_review)}`}
              title="Reject candidate"
            >
              <Icon name="close" size="sm" />
            </button>
            <button
              type="button"
              className="board-expand"
              onClick={toggle}
              aria-expanded={expanded}
              aria-controls={`breakdown-${item.application_id}`}
              aria-label={expanded ? 'Hide score breakdown' : 'Show score breakdown'}
            >
              <Icon name={expanded ? 'chevron-up' : 'chevron-down'} size="sm" />
            </button>
          </div>
        </td>
      </tr>
      {expanded ? (
        <tr className="board-expanded">
          <td colSpan={6}>
            <div className="board-expanded__inner" id={`breakdown-${item.application_id}`}>
              {applicationApi.error ? (
                <ErrorState error={applicationApi.error} compact onRetry={() => applicationApi.refresh()} />
              ) : applicationApi.loading && !application ? (
                <div className="board-expanded__grid">
                  <div className="stack stack--sm">
                    <Skeleton width="45%" height={14} />
                    <Skeleton width="100%" height={12} />
                    <Skeleton width="100%" height={12} />
                    <Skeleton width="88%" height={12} />
                  </div>
                  <div className="stack stack--sm">
                    <Skeleton width="55%" height={14} />
                    <Skeleton width="90%" height={12} />
                    <Skeleton width="70%" height={12} />
                  </div>
                </div>
              ) : application ? (
                <div className="board-expanded__grid">
                  <section>
                    <h4 className="board-expanded__title">Score breakdown</h4>
                    <ScoreBreakdown
                      breakdown={application.breakdown}
                      score={application.score}
                      weights={job.weights}
                      compact
                    />
                  </section>
                  <section className="board-expanded__side">
                    <h4 className="board-expanded__title">Skill signal</h4>
                    <div className="board-expanded__skills">
                      <div>
                        <span className="detail-section__label">Matched</span>
                        <SkillChips
                          skills={application.matched_skills || item.matched_skills}
                          tone="matched"
                          emptyLabel="None matched"
                        />
                      </div>
                      <div>
                        <span className="detail-section__label">Missing</span>
                        <SkillChips
                          skills={application.missing_skills || item.missing_skills}
                          tone="missing"
                          emptyLabel="Nothing missing"
                        />
                      </div>
                    </div>

                    <dl className="detail-list detail-list--compact">
                      <div>
                        <dt>Applied</dt>
                        <dd>{formatRelative(item.applied_at)}</dd>
                      </div>
                      <div>
                        <dt>Application</dt>
                        <dd className="mono">{item.application_id}</dd>
                      </div>
                      {application.email && !job.blind_review ? (
                        <div>
                          <dt>Email</dt>
                          <dd>{application.email}</dd>
                        </div>
                      ) : null}
                      {application.location && !job.blind_review ? (
                        <div>
                          <dt>Location</dt>
                          <dd>{application.location}</dd>
                        </div>
                      ) : null}
                    </dl>

                    <div className="board-expanded__decisions">
                      <span className="detail-section__label">Set decision</span>
                      <div className="decision-options">
                        {QUICK_DECISIONS.map((decision) => (
                          <button
                            key={decision}
                            type="button"
                            className={`decision-chip decision-chip--${decision.toLowerCase()} ${item.decision === decision ? 'is-active' : ''}`}
                            onClick={() => onDecision(item, decision)}
                            disabled={locked || busy || item.decision === decision}
                          >
                            {DECISION_LABELS[decision]}
                          </button>
                        ))}
                      </div>
                      {locked ? (
                        <p className="field__hint">Reopen the role to change decisions.</p>
                      ) : null}
                    </div>

                    <div className="row row--between" style={{ marginTop: 14 }}>
                      <Link
                        to={`/admin/jobs/${job.job_id}/applications/${item.application_id}`}
                        className="btn btn--secondary btn--sm"
                      >
                        Open full profile <Icon name="arrow-right" size="sm" />
                      </Link>
                      <span className="muted" style={{ fontSize: '0.74rem' }}>
                        Updated {formatRelative(boardTime(item))}
                      </span>
                    </div>
                  </section>
                </div>
              ) : null}
            </div>
          </td>
        </tr>
      ) : null}
    </Fragment>
  );
}

function boardTime(item) {
  return item.scored_at || item.applied_at || null;
}

export default function LeaderboardPage() {
  const { job, refreshJob, streamStatus, lastEvent } = useOutletContext();
  const toast = useToast();
  const revision = useLiveRefresh(lastEvent, LIVE_TYPES, { delay: 500 });

  const [search, setSearch] = useState('');
  const debouncedSearch = useDebounce(search, 250);
  const [decisionFilter, setDecisionFilter] = useState('ALL');
  const [minScore, setMinScore] = useState('');
  const [includeKnocked, setIncludeKnocked] = useState(false);
  const [page, setPage] = useState(1);
  const [liveStats, setLiveStats] = useState(null);
  const [flashIds, setFlashIds] = useState(() => new Set());
  const [decisionBusy, setDecisionBusy] = useState('');
  const [pendingDecision, setPendingDecision] = useState(null);
  const [selectedIds, setSelectedIds] = useState([]);
  const previousItems = useRef(new Map());

  const boardApi = useApi(
    ({ signal }) =>
      getLeaderboard(
        job.job_id,
        {
          limit: PAGE_SIZE,
          offset: (page - 1) * PAGE_SIZE,
          search: debouncedSearch.trim() || undefined,
          include_knocked_out: includeKnocked,
          decision: decisionFilter === 'ALL' ? undefined : decisionFilter,
          min_score: minScore === '' ? undefined : Number(minScore),
        },
        { signal },
      ),
    [job.job_id, decisionFilter, minScore, includeKnocked, debouncedSearch, page, revision],
  );

  const statsApi = useApi(
    ({ signal }) => getJobStats(job.job_id, { signal }),
    [job.job_id, revision],
  );

  useEffect(() => {
    setPage(1);
  }, [debouncedSearch, decisionFilter, minScore, includeKnocked]);

  useEffect(() => {
    if (lastEvent?.type === 'STATS' && lastEvent.data) {
      setLiveStats(lastEvent.data);
    }
    if (lastEvent?.type === 'JOB_CLOSED') refreshJob({ silent: true });
  }, [lastEvent, refreshJob]);

  useEffect(() => {
    const items = boardApi.data?.items;
    if (!items) return undefined;
    const next = new Map();
    const changed = new Set();
    items.forEach((item) => {
      const signature = `${item.score}|${item.decision}|${item.knocked_out}`;
      next.set(item.application_id, signature);
      const previous = previousItems.current.get(item.application_id);
      if (previous && previous !== signature) changed.add(item.application_id);
    });
    previousItems.current = next;
    if (changed.size > 0) {
      setFlashIds(changed);
      const timer = window.setTimeout(() => setFlashIds(new Set()), 2600);
      return () => window.clearTimeout(timer);
    }
    return undefined;
  }, [boardApi.data]);

  const items = boardApi.data?.items || [];
  const total = boardApi.data?.total ?? items.length;
  const knockedOutCount = liveStats?.knocked_out ?? statsApi.data?.knocked_out;
  const queuedCount = liveStats?.queued ?? statsApi.data?.applications?.queued;
  const pageCount = Math.max(1, Math.ceil(total / PAGE_SIZE));
  const safePage = Math.min(page, pageCount);
  const pageItems = items;
  const podium = safePage === 1 ? items.filter((item) => !item.knocked_out).slice(0, 3) : [];
  const podiumOrder =
    podium.length <= 1 ? podium : podium.length === 2 ? [podium[1], podium[0]] : [podium[1], podium[0], podium[2]];
  const showPodium =
    safePage === 1 &&
    !debouncedSearch.trim() &&
    decisionFilter === 'ALL' &&
    minScore === '' &&
    podium.length > 0;

  const hasFilters =
    Boolean(debouncedSearch.trim()) ||
    decisionFilter !== 'ALL' ||
    minScore !== '' ||
    includeKnocked;
  const updatedAt = boardApi.data?.updated_at;

  const toggleCompareId = (appId) => {
    setSelectedIds((prev) => {
      if (prev.includes(appId)) return prev.filter((id) => id !== appId);
      if (prev.length >= 5) {
        toast.warning('Compare limit reached', 'You can compare up to 5 candidates at a time.');
        return prev;
      }
      return [...prev, appId];
    });
  };

  const resetFilters = () => {
    setSearch('');
    setDecisionFilter('ALL');
    setMinScore('');
    setIncludeKnocked(false);
    setPage(1);
  };

  const runDecision = async (item, nextDecision, note = '') => {
    if (job.status === 'CLOSED') {
      toast.warning('Role closed', 'Reopen the job to update candidate decisions.');
      return;
    }
    setDecisionBusy(item.application_id);
    try {
      await setDecision(job.job_id, item.application_id, nextDecision, note);
      toast.success(
        `Candidate ${DECISION_LABELS[nextDecision].toLowerCase()}`,
        `${candidateName(item, job.blind_review)} · decision saved.`,
      );
      boardApi.refresh({ silent: true });
    } catch (error) {
      toast.error('Could not save decision', error.message);
    } finally {
      setDecisionBusy('');
    }
  };

  const requestDecision = (item, nextDecision) => {
    if (nextDecision === 'NEW') {
      runDecision(item, nextDecision, '');
      return;
    }
    setPendingDecision({ item, decision: nextDecision });
  };

  const confirmPendingDecision = async (note) => {
    if (!pendingDecision) return;
    await runDecision(pendingDecision.item, pendingDecision.decision, note);
    setPendingDecision(null);
  };

  const exportCsv = async () => {
    let rows = pageItems;
    try {
      const full = await getLeaderboard(job.job_id, {
        limit: 100,
        offset: 0,
        search: debouncedSearch.trim() || undefined,
        include_knocked_out: includeKnocked,
        decision: decisionFilter === 'ALL' ? undefined : decisionFilter,
        min_score: minScore === '' ? undefined : Number(minScore),
      });
      if (full?.items?.length) rows = full.items;
    } catch {
      // Fall back to currently loaded page rows if full export fetch fails.
    }
    if (rows.length === 0) return;
    const header = [
      'Rank',
      'Candidate',
      'Score',
      'Decision',
      'Knocked out',
      'Matched skills',
      'Missing skills',
      'Years experience',
      'Education',
      'Applied at',
      'Application ID',
    ];
    const content = [
      header.map(csvEscape).join(','),
      ...rows.map((item) =>
        [
          item.rank,
          candidateName(item, job.blind_review),
          item.score ?? '',
          item.decision,
          item.knocked_out ? 'yes' : 'no',
          item.matched_skills.join('; '),
          item.missing_skills.join('; '),
          item.years_experience,
          item.education,
          item.applied_at || '',
          item.application_id,
        ]
          .map(csvEscape)
          .join(','),
      ),
    ].join('\n');
    const blob = new Blob([content], { type: 'text/csv;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = `leaderboard-job-${job.job_id}.csv`;
    document.body.appendChild(link);
    link.click();
    link.remove();
    URL.revokeObjectURL(url);
    toast.success('Leaderboard exported', `${formatNumber(rows.length)} candidates saved to CSV.`);
  };

  return (
    <div className="page-stack">
      {job.blind_review ? (
        <div className="blind-banner">
          <span className="blind-banner__icon" aria-hidden="true">
            <Icon name="eye-off" />
          </span>
          <div>
            <strong>Blind review is on.</strong>
            Candidate names and contact details are hidden in every recruiter view while the
            engine ranks on merit.
          </div>
        </div>
      ) : null}

      <section className="board-hero" aria-labelledby="board-title">
        <div className="board-hero__copy">
          <span className="board-hero__eyebrow">
            <LiveIndicator status={streamStatus} />
            <span>Real-time ranking</span>
          </span>
          <h2 id="board-title">Top talent, ranked the moment scores land.</h2>
          <p>
            Expand any candidate to inspect the weighted score breakdown, review matched skills and
            move them through your pipeline without leaving the board.
          </p>
        </div>
        <div className="board-hero__stats">
          <div>
            <span>In ranking</span>
            <strong>{formatNumber(boardApi.data?.total ?? items.length)}</strong>
          </div>
          <div>
            <span>Knocked out</span>
            <strong>{knockedOutCount != null ? formatNumber(knockedOutCount) : '—'}</strong>
          </div>
          <div>
            <span>Queued</span>
            <strong>{queuedCount != null ? formatNumber(queuedCount) : '—'}</strong>
          </div>
        </div>
      </section>

      {boardApi.error ? (
        <Card>
          <ErrorState error={boardApi.error} onRetry={() => boardApi.refresh()} />
        </Card>
      ) : (
        <>
          <div className="leaderboard-toolbar">
            <SearchInput
              value={search}
              onChange={setSearch}
              placeholder="Search name or skill…"
              label="Search candidates"
            />
            <label className="field field--inline">
              <span className="field__label">Decision</span>
              <select
                className="select select--sm"
                value={decisionFilter}
                onChange={(event) => setDecisionFilter(event.target.value)}
                aria-label="Filter by decision"
              >
                <option value="ALL">All decisions</option>
                {DECISIONS.map((value) => (
                  <option key={value} value={value}>
                    {DECISION_LABELS[value]}
                  </option>
                ))}
              </select>
            </label>
            <label className="field field--inline">
              <span className="field__label">Min score</span>
              <input
                className="input input--sm"
                type="number"
                min="0"
                max="100"
                step="1"
                value={minScore}
                onChange={(event) => setMinScore(event.target.value)}
                placeholder="0"
                aria-label="Minimum score"
                style={{ width: 84 }}
              />
            </label>
            <label className="toggle">
              <input
                type="checkbox"
                checked={includeKnocked}
                onChange={(event) => setIncludeKnocked(event.target.checked)}
              />
              <span>Show knocked out</span>
            </label>
            <div className="leaderboard-toolbar__actions">
              {selectedIds.length > 0 ? (
                <Button
                  variant={selectedIds.length >= 2 ? 'primary' : 'secondary'}
                  size="sm"
                  icon="users"
                  disabled={selectedIds.length < 2}
                  to={`/admin/jobs/${job.job_id}/compare?ids=${encodeURIComponent(selectedIds.join(','))}`}
                >
                  Compare ({selectedIds.length})
                </Button>
              ) : null}
              {hasFilters ? (
                <Button variant="ghost" size="sm" icon="close" onClick={resetFilters}>
                  Reset
                </Button>
              ) : null}
              <Button
                variant="secondary"
                size="sm"
                icon="download"
                onClick={exportCsv}
                disabled={pageItems.length === 0}
              >
                Export CSV
              </Button>
            </div>
          </div>

          {showPodium ? (
            <div className={`podium podium--${podiumOrder.length}`}>
              {podiumOrder.map((item) => (
                <Link
                  key={item.application_id}
                  to={`/admin/jobs/${job.job_id}/applications/${item.application_id}`}
                  className={`podium__card podium__card--${item.rank}`}
                >
                  <span className="podium__medal" aria-hidden="true">
                    <Icon name="trophy" size="sm" />
                    <span>#{item.rank}</span>
                  </span>
                  <Avatar
                    name={item.name}
                    hidden={job.blind_review || !item.name}
                    size="lg"
                    className="podium__avatar"
                  />
                  <span className="podium__name">{candidateName(item, job.blind_review)}</span>
                  <span className="podium__meta">
                    {item.years_experience} yrs · {item.matched_skills.length} matched
                  </span>
                  <span className="podium__score">
                    {formatScore(item.score)}
                    <small>/100</small>
                  </span>
                  <span className="podium__bar">
                    <span style={{ width: `${Math.min(100, Math.max(0, item.score || 0))}%` }} />
                  </span>
                </Link>
              ))}
            </div>
          ) : null}

          <Card flush className="board">
            <div className="board__head">
              <div>
                <h3>Ranked candidates</h3>
                <p>
                  {formatNumber(pageItems.length)} shown of {formatNumber(total)}
                  {updatedAt ? ` · updated ${formatRelative(updatedAt)}` : ''}
                </p>
              </div>
              <div className="board__legend">
                <span><span className="legend-dot legend-dot--matched" /> Matched</span>
                <span><span className="legend-dot legend-dot--missing" /> Missing</span>
                <span><span className="legend-dot legend-dot--knocked" /> Knockout</span>
              </div>
            </div>

            <div className="board__scroll">
              <table className="board__table" aria-label="Candidate leaderboard">
                <thead>
                  <tr>
                    <th scope="col" style={{ width: 84 }}>Rank</th>
                    <th scope="col">Candidate</th>
                    <th scope="col" style={{ width: 128 }}>Score</th>
                    <th scope="col" style={{ width: 190 }}>Skills signal</th>
                    <th scope="col" style={{ width: 120 }}>Decision</th>
                    <th scope="col" style={{ width: 205 }}><span className="sr-only">Actions</span></th>
                  </tr>
                </thead>
                <tbody>
                  {boardApi.loading && !boardApi.data
                    ? Array.from({ length: 6 }).map((_, index) => (
                        <tr key={index} className="leaderboard-row">
                          <td><Skeleton circle width={30} height={30} /></td>
                          <td>
                            <div className="candidate-cell">
                              <Skeleton circle width={38} height={38} />
                              <div className="grow stack stack--sm">
                                <Skeleton width="55%" height={12} />
                                <Skeleton width="38%" height={9} />
                              </div>
                            </div>
                          </td>
                          <td><Skeleton width="80%" height={12} /></td>
                          <td><Skeleton width="90%" height={12} /></td>
                          <td><Skeleton width={70} height={20} /></td>
                          <td><Skeleton width={150} height={28} /></td>
                        </tr>
                      ))
                    : pageItems.map((item) => (
                        <LeaderboardRow
                          key={item.application_id}
                          item={item}
                          job={job}
                          revision={revision}
                          flash={flashIds.has(item.application_id)}
                          selected={selectedIds.includes(item.application_id)}
                          onToggleSelect={toggleCompareId}
                          onDecision={requestDecision}
                          decisionBusy={decisionBusy}
                        />
                      ))}
                </tbody>
              </table>
              {!boardApi.loading && pageItems.length === 0 ? (
                hasFilters ? (
                  <EmptyState
                    icon="search"
                    title="No candidates match those filters"
                    description="Try a higher minimum score, another decision state, or reset the filters."
                    action={
                      <Button variant="secondary" size="sm" onClick={resetFilters}>
                        Reset filters
                      </Button>
                    }
                  />
                ) : (
                  <EmptyState
                    icon="trophy"
                    title="The leaderboard is waiting for its first score"
                    description="Applications are scored automatically after submission. Share the apply link to start collecting candidates."
                    action={
                      <Button variant="secondary" size="sm" to={`/apply/${job.job_id}`} target="_blank" rel="noreferrer">
                        Open apply page
                      </Button>
                    }
                  />
                )
              ) : null}
            </div>

            <Pagination
              page={safePage}
              pageSize={PAGE_SIZE}
              total={total}
              itemLabel="candidates"
              onChange={setPage}
              disabled={boardApi.loading}
            />
            {total > items.length ? (
              <div className="board__footnote">
                <Icon name="info" size="sm" />
                Loaded {items.length} candidates for page {safePage} of {pageCount} ({formatNumber(total)} total).
                Changing pages fetches the next batch from the server.
              </div>
            ) : null}
          </Card>
        </>
      )}

      <DecisionNoteModal
        open={Boolean(pendingDecision)}
        candidateName={
          pendingDecision ? candidateName(pendingDecision.item, job.blind_review) : ''
        }
        decision={pendingDecision?.decision || 'SHORTLISTED'}
        initialNote={pendingDecision?.item?.decision_note || ''}
        loading={Boolean(decisionBusy)}
        onConfirm={confirmPendingDecision}
        onCancel={() => setPendingDecision(null)}
      />
    </div>
  );
}
