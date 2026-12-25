import React from 'react';
import {createRoot} from 'react-dom/client';
import MapOnly from './map-only';
import ErrorBoundary from './error-boundary';
// Avoid duplicate production mounts of all live feed/map effects.
createRoot(document.getElementById('root')!).render(<ErrorBoundary><MapOnly/></ErrorBoundary>);
