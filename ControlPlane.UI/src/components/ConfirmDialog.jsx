import { useLanguage } from '../i18n/LanguageContext.jsx'

function ConfirmDialog({ open, title, message, confirmLabel, onConfirm, onCancel }) {
  const { t } = useLanguage()
  if (!open) return null

  return (
    <div className="modal-overlay" onClick={onCancel}>
      <div className="modal-card" onClick={(e) => e.stopPropagation()}>
        <h3>{title}</h3>
        <p>{message}</p>
        <div className="modal-actions">
          <button type="button" className="ghost-button" onClick={onCancel}>
            {t('confirmDialog.cancel')}
          </button>
          <button type="button" className="danger-button" onClick={onConfirm}>
            {confirmLabel || t('confirmDialog.confirm')}
          </button>
        </div>
      </div>
    </div>
  )
}

export default ConfirmDialog
