export const EVENTS = {
  jobsChanged: 'smart-hiring:jobs-changed',
  unauthorized: 'smart-hiring:unauthorized',
};

export function emitJobsChanged() {
  window.dispatchEvent(new Event(EVENTS.jobsChanged));
}

export function emitUnauthorized() {
  window.dispatchEvent(new Event(EVENTS.unauthorized));
}
