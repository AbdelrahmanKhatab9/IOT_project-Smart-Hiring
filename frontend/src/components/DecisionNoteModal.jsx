import { useEffect, useState } from 'react';
import Button from './Button';
import Modal from './Modal';
import { DecisionBadge } from './Badge';
import { DECISION_LABELS } from '../utils/constants';
import { DECISION_REASON_PRESETS } from '../utils/decisionReasons';

export default function DecisionNoteModal({
  open,
  candidateName,
  decision,
  initialNote = '',
  loading = false,
  onConfirm,
  onCancel,
}) {
  const [note, setNote] = useState(initialNote);

  useEffect(() => {
    if (open) setNote(initialNote || '');
  }, [open, initialNote, decision]);

  const label = DECISION_LABELS[decision] || decision;
  const presets = DECISION_REASON_PRESETS[decision] || [];
  const variant =
    decision === 'REJECTED' ? 'danger' : decision === 'HIRED' ? 'success' : 'primary';

  const handleSubmit = (event) => {
    event?.preventDefault();
    if (loading) return;
    onConfirm?.(note.trim());
  };

  return (
    <Modal
      open={open}
      onClose={loading ? undefined : onCancel}
      title={`${label} candidate`}
      description={
        candidateName
          ? `Add a message explaining this decision for ${candidateName}.`
          : 'Add a message explaining this decision.'
      }
      size="sm"
      dismissible={!loading}
      showClose={!loading}
      footer={
        <>
          <Button variant="secondary" onClick={onCancel} disabled={loading}>
            Cancel
          </Button>
          <Button variant={variant} onClick={handleSubmit} loading={loading}>
            Save {label.toLowerCase()}
          </Button>
        </>
      }
    >
      <form onSubmit={handleSubmit} className="stack">
        <div className="row" style={{ gap: 8 }}>
          <span className="muted" style={{ fontSize: '0.84rem' }}>New decision:</span>
          <DecisionBadge value={decision} />
        </div>

        <label className="field">
          <span className="field__label">Message to candidate (reason)</span>
          <textarea
            className="textarea"
            rows={4}
            maxLength={1000}
            data-autofocus
            value={note}
            onChange={(event) => setNote(event.target.value)}
            placeholder={`Explain why this candidate is ${label.toLowerCase()} (shown on their application tracker)…`}
          />
          <span className="field__hint">
            Visible to the candidate on their application tracker · {note.length}/1000
          </span>
        </label>

        {presets.length > 0 ? (
          <div className="stack stack--sm">
            <span className="field__label">Quick templates</span>
            <div className="stack stack--sm">
              {presets.map((preset) => (
                <button
                  key={preset}
                  type="button"
                  className="btn btn--ghost btn--sm"
                  style={{
                    justifyContent: 'flex-start',
                    textAlign: 'left',
                    height: 'auto',
                    padding: '6px 10px',
                    whiteSpace: 'normal',
                  }}
                  onClick={() => setNote(preset)}
                >
                  {preset}
                </button>
              ))}
            </div>
          </div>
        ) : null}
      </form>
    </Modal>
  );
}
