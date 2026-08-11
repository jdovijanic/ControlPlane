import { useLanguage } from '../i18n/LanguageContext.jsx'

function ActivityLog({ activity }) {
  const { t } = useLanguage()
  return (
    <>
      <div className="section-head" style={{ marginTop: 18 }}>
        <h2>{t('activityLog.title')}</h2>
      </div>
      <div className="activity-log">
        {activity.length === 0 && <p className="empty">{t('activityLog.none')}</p>}
        {activity.map((item) => <p key={item}>{item}</p>)}
      </div>
    </>
  )
}

export default ActivityLog
