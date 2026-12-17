import { useRef, useState } from 'react';
import Icon from './Icon';
import { formatBytes } from '../utils/format';

const DEFAULT_ACCEPT = '.pdf,.docx,.txt';
const ALLOWED_EXTENSIONS = ['pdf', 'docx', 'txt'];

function extensionOf(name) {
  const parts = String(name || '').toLowerCase().split('.');
  return parts.length > 1 ? parts.pop() : '';
}

export default function FileDropzone({
  file,
  onFile,
  accept = DEFAULT_ACCEPT,
  maxSizeMB = 10,
  disabled = false,
  hint = 'PDF, DOCX or TXT · up to 10 MB',
  label = 'Upload your CV',
}) {
  const inputRef = useRef(null);
  const [dragging, setDragging] = useState(false);
  const [error, setError] = useState('');

  const selectFile = (candidate) => {
    if (!candidate) return;
    const extension = extensionOf(candidate.name);
    if (!ALLOWED_EXTENSIONS.includes(extension)) {
      setError('Choose a PDF, DOCX or TXT file.');
      return;
    }
    if (candidate.size > maxSizeMB * 1024 * 1024) {
      setError(`File is too large. The limit is ${maxSizeMB} MB.`);
      return;
    }
    setError('');
    onFile(candidate);
  };

  const openPicker = () => {
    if (disabled) return;
    inputRef.current?.click();
  };

  const clear = () => {
    setError('');
    onFile(null);
    if (inputRef.current) inputRef.current.value = '';
  };

  return (
    <div>
      <input
        ref={inputRef}
        type="file"
        className="file-input"
        accept={accept}
        disabled={disabled}
        onChange={(event) => {
          selectFile(event.target.files?.[0]);
          event.target.value = '';
        }}
        tabIndex={-1}
        aria-hidden="true"
      />
      <div
        className={`dropzone ${dragging ? 'dropzone--active' : ''} ${disabled ? 'dropzone--disabled' : ''}`.trim()}
        role="button"
        tabIndex={disabled ? -1 : 0}
        aria-label={label}
        onClick={openPicker}
        onKeyDown={(event) => {
          if (event.key === 'Enter' || event.key === ' ') {
            event.preventDefault();
            openPicker();
          }
        }}
        onDragOver={(event) => {
          event.preventDefault();
          if (!disabled) setDragging(true);
        }}
        onDragLeave={() => setDragging(false)}
        onDrop={(event) => {
          event.preventDefault();
          setDragging(false);
          if (disabled) return;
          selectFile(event.dataTransfer.files?.[0]);
        }}
      >
        {file ? (
          <>
            <div className="dropzone__file" onClick={(event) => event.stopPropagation()}>
              <span className="dropzone__file-icon" aria-hidden="true">
                <Icon name="file-text" />
              </span>
              <div className="grow">
                <div className="dropzone__file-name">{file.name}</div>
                <div className="dropzone__file-meta">
                  {formatBytes(file.size)} · ready to upload
                </div>
              </div>
              <button
                type="button"
                className="btn btn--ghost btn--sm btn--icon"
                onClick={clear}
                aria-label="Remove CV file"
              >
                <Icon name="close" size="sm" />
              </button>
            </div>
            <span className="dropzone__hint">Click to replace this file</span>
          </>
        ) : (
          <>
            <span className="dropzone__icon" aria-hidden="true">
              <Icon name="upload" />
            </span>
            <span className="dropzone__title">
              Drop your CV here or <span>browse files</span>
            </span>
            <span className="dropzone__hint">{hint}</span>
          </>
        )}
        {error ? <span className="dropzone__error">{error}</span> : null}
      </div>
    </div>
  );
}
