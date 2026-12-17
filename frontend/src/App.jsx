import { Suspense, lazy } from 'react';
import { Navigate, Route, Routes, useLocation } from 'react-router-dom';
import Skeleton from './components/Skeleton';
import { useApp } from './contexts/AppContext';
import AppLayout from './layouts/AppLayout';
import PublicLayout from './layouts/PublicLayout';

const AdminLoginPage = lazy(() => import('./pages/AdminLoginPage'));
const AllApplicationsPage = lazy(() => import('./pages/AllApplicationsPage'));
const AnalyticsPage = lazy(() => import('./pages/AnalyticsPage'));
const ApplicationDetailPage = lazy(() => import('./pages/ApplicationDetailPage'));
const ApplicationStatusPage = lazy(() => import('./pages/ApplicationStatusPage'));
const ApplyPage = lazy(() => import('./pages/ApplyPage'));
const CandidateComparePage = lazy(() => import('./pages/CandidateComparePage'));
const DashboardPage = lazy(() => import('./pages/DashboardPage'));
const JobApplicationsPage = lazy(() => import('./pages/JobApplicationsPage'));
const JobLayout = lazy(() => import('./pages/JobLayout'));
const JobOverviewPage = lazy(() => import('./pages/JobOverviewPage'));
const JobsPage = lazy(() => import('./pages/JobsPage'));
const LeaderboardPage = lazy(() => import('./pages/LeaderboardPage'));
const NotFoundPage = lazy(() => import('./pages/NotFoundPage'));
const PublicJobsPage = lazy(() => import('./pages/PublicJobsPage'));
const SettingsPage = lazy(() => import('./pages/SettingsPage'));

function RouteFallback() {
  return (
    <div className="page-stack" style={{ padding: 'var(--space-6)' }}>
      <Skeleton width="35%" height={28} />
      <Skeleton width="100%" height={180} radius={12} />
    </div>
  );
}

function RequireAdmin({ children }) {
  const { isAdmin } = useApp();
  const location = useLocation();
  if (!isAdmin) {
    return (
      <Navigate
        to="/admin/login"
        state={{ from: `${location.pathname}${location.search}` }}
        replace
      />
    );
  }
  return children;
}

export default function App() {
  return (
    <Suspense fallback={<RouteFallback />}>
      <Routes>
        <Route element={<PublicLayout />}>
          <Route index element={<PublicJobsPage />} />
          <Route path="apply/:jobId" element={<ApplyPage />} />
          <Route path="status" element={<ApplicationStatusPage />} />
          <Route path="status/:applicationId" element={<ApplicationStatusPage />} />
          <Route path="admin/login" element={<AdminLoginPage />} />
          <Route path="*" element={<NotFoundPage />} />
        </Route>

        <Route
          path="admin"
          element={
            <RequireAdmin>
              <AppLayout />
            </RequireAdmin>
          }
        >
          <Route index element={<DashboardPage />} />
          <Route path="jobs" element={<JobsPage />} />
          <Route path="applications" element={<AllApplicationsPage />} />
          <Route path="jobs/:jobId" element={<JobLayout />}>
            <Route index element={<JobOverviewPage />} />
            <Route path="leaderboard" element={<LeaderboardPage />} />
            <Route path="applications" element={<JobApplicationsPage />} />
            <Route path="applications/:applicationId" element={<ApplicationDetailPage />} />
            <Route path="compare" element={<CandidateComparePage />} />
            <Route path="analytics" element={<AnalyticsPage />} />
          </Route>
          <Route path="settings" element={<SettingsPage />} />
          <Route path="*" element={<NotFoundPage />} />
        </Route>

        <Route path="jobs" element={<Navigate to="/admin/jobs" replace />} />
        <Route path="jobs/*" element={<Navigate to="/admin/jobs" replace />} />
        <Route path="settings" element={<Navigate to="/admin/settings" replace />} />
      </Routes>
    </Suspense>
  );
}
