import { useCallback, useState } from 'react';
import Button from './Button';
import DecisionNoteModal from './DecisionNoteModal';
import { setDecision } from '../services/applications';
import { DECISION_LABELS } from '../utils/constants';

/**
 * Provides optimistic 1-click shortlist/reject updates with a reason modal for paginated application tables.
 */
export function useQuickDecision(appsApi, toast) {
  const [busyId, setBusyId] = useState('');
  const [pending, setPending] = useState(null);

  const commitDecision = useCallback(
    async (app, nextDecision, note = '', jobIdOverride) => {
      if (!app?.application_id || busyId) return;
      const jobId = jobIdOverride ?? app.job_id;
      const prevDecision = app.decision;
      const prevNote = app.decision_note;

      setBusyId(app.application_id);
      appsApi.setData((prev) => {
        if (!prev?.items) return prev;
        return {
          ...prev,
          items: prev.items.map((row) =>
            row.application_id === app.application_id
              ? { ...row, decision: nextDecision, decision_note: note }
              : row,
          ),
        };
      });

      try {
        await setDecision(jobId, app.application_id, nextDecision, note);
        toast.success(
          DECISION_LABELS[nextDecision] || nextDecision,
          `${app.name || app.application_id} marked ${DECISION_LABELS[nextDecision] || nextDecision}.`,
        );
      } catch (err) {
        appsApi.setData((prev) => {
          if (!prev?.items) return prev;
          return {
            ...prev,
            items: prev.items.map((row) =>
              row.application_id === app.application_id
                ? { ...row, decision: prevDecision, decision_note: prevNote }
                : row,
            ),
          };
        });
        toast.error('Could not update decision', err?.message || 'Please try again.');
      } finally {
        setBusyId('');
        setPending(null);
      }
    },
    [appsApi, busyId, toast],
  );

  const trigger = useCallback(
    (app, targetDecision, jobIdOverride) => {
      if (!app?.application_id || busyId) return;
      if (app.decision === targetDecision) {
        commitDecision(app, 'NEW', '', jobIdOverride);
        return;
      }
      setPending({ app, decision: targetDecision, jobIdOverride });
    },
    [busyId, commitDecision],
  );

  const decisionModal = (
    <DecisionNoteModal
      open={Boolean(pending)}
      candidateName={pending?.app?.name || pending?.app?.application_id}
      decision={pending?.decision || 'SHORTLISTED'}
      initialNote={pending?.app?.decision_note || ''}
      loading={Boolean(busyId)}
      onCancel={() => setPending(null)}
      onConfirm={(note) => {
        if (!pending) return;
        commitDecision(pending.app, pending.decision, note, pending.jobIdOverride);
      }}
    />
  );

  return { busyId, trigger, decisionModal };
}

/**
 * Compact 1-click shortlist / reject icon buttons that stop table row click propagation.
 */
export default function QuickDecisionButtons({ app, busyId, onDecision, disabled = false }) {
  const isBusy = busyId === app.application_id;
  const isShortlisted = app.decision === 'SHORTLISTED';
  const isRejected = app.decision === 'REJECTED';

  return (
    <div
      className="row"
      style={{ gap: 4, justifyContent: 'flex-end' }}
      onClick={(event) => event.stopPropagation()}
    >
      <Button
        size="sm"
        variant={isShortlisted ? 'secondary' : 'ghost'}
        icon="check"
        loading={isBusy}
        disabled={disabled || Boolean(busyId)}
        aria-label={isShortlisted ? 'Undo shortlist' : 'Shortlist candidate'}
        title={isShortlisted ? 'Shortlisted (click to reset)' : 'Shortlist'}
        onClick={(event) => {
          event.stopPropagation();
          onDecision(app, 'SHORTLISTED');
        }}
      />
      <Button
        size="sm"
        variant={isRejected ? 'danger' : 'ghost'}
        icon="close"
        disabled={disabled || Boolean(busyId)}
        aria-label={isRejected ? 'Undo reject' : 'Reject candidate'}
        title={isRejected ? 'Rejected (click to reset)' : 'Reject'}
        onClick={(event) => {
          event.stopPropagation();
          onDecision(app, 'REJECTED');
        }}
      />
    </div>
  );
}
