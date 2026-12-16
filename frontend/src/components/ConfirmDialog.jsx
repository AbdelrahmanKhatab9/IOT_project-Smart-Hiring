import Button from './Button';
import Icon from './Icon';
import Modal from './Modal';

export default function ConfirmDialog({
  open,
  title = 'Confirm action',
  children,
  confirmLabel = 'Confirm',
  cancelLabel = 'Cancel',
  onConfirm,
  onCancel,
  loading = false,
  tone = 'danger',
  icon,
}) {
  const confirmVariant = tone === 'danger' ? 'danger' : tone === 'success' ? 'success' : 'primary';
  const defaultIcon = tone === 'danger' ? 'alert-triangle' : tone === 'success' ? 'check-circle' : 'info';

  return (
    <Modal
      open={open}
      onClose={loading ? undefined : onCancel}
      title={title}
      size="sm"
      className="modal--confirm"
      dismissible={!loading}
      showClose={!loading}
      footer={
        <>
          <Button variant="secondary" onClick={onCancel} disabled={loading}>
            {cancelLabel}
          </Button>
          <Button variant={confirmVariant} onClick={onConfirm} loading={loading}>
            {confirmLabel}
          </Button>
        </>
      }
    >
      <div className="row" style={{ alignItems: 'flex-start', gap: 12 }}>
        <span
          className={`empty-state__icon ${tone === 'danger' ? 'empty-state__icon--danger' : ''}`}
          style={{ width: 40, height: 40, borderRadius: 12, margin: 0 }}
          aria-hidden="true"
        >
          <Icon name={icon || defaultIcon} size="sm" />
        </span>
        <div className="confirm-message">{children}</div>
      </div>
    </Modal>
  );
}
