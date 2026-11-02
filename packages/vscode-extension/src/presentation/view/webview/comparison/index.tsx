import { createRoot } from 'react-dom/client';
import { type ComparisonInput, ComparisonView } from './ComparisonView';

// Get initial data from window
declare global {
  interface Window {
    initialData: ComparisonInput;
  }
}

const container = document.getElementById('root');
if (container) {
  const root = createRoot(container);
  root.render(<ComparisonView initial={window.initialData} />);
}
