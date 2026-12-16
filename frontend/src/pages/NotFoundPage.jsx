import { Link, useLocation } from 'react-router-dom';
import Button from '../components/Button';
import Card from '../components/Card';
import EmptyState from '../components/EmptyState';
import Icon from '../components/Icon';

export default function NotFoundPage() {
  const location = useLocation();

  return (
    <Card>
      <EmptyState
        icon="search"
        title="Page not found"
        description={`We could not find ${location.pathname}. It may have moved, or the link is incomplete.`}
        action={
          <Button icon="briefcase" to="/">
            Browse open jobs
          </Button>
        }
        secondaryAction={
          <Button variant="secondary" icon="lock" to="/admin">
            Admin console
          </Button>
        }
      />
      <div className="row" style={{ justifyContent: 'center', marginTop: 8 }}>
        <Link to="/status" className="back-link">
          <Icon name="target" size="sm" /> Check an application status
        </Link>
      </div>
    </Card>
  );
}
