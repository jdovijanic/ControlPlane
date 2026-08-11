import { useState } from 'react'

export function useActivityLog() {
  const [activity, setActivity] = useState([])

  const appendActivity = (text) => {
    setActivity((prev) => [`${new Date().toLocaleTimeString('en-US')} • ${text}`, ...prev.slice(0, 19)])
  }

  return { activity, appendActivity }
}
