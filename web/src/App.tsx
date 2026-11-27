import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { AdminPage } from './pages/AdminPage';
import { AuthPage } from './pages/AuthPage';
import { ChatPage } from './pages/ChatPage';
import { useAuthStore } from './stores/authStore';

export function App() {
  const token = useAuthStore((s) => s.accessToken);
  const role = useAuthStore((s) => s.role);

  return (
    <BrowserRouter>
      <Routes>
        <Route
          path="/auth"
          element={token ? <Navigate to="/chat" replace /> : <AuthPage />}
        />
        <Route
          path="/chat"
          element={token ? <ChatPage /> : <Navigate to="/auth" replace />}
        />
        <Route
          path="/admin"
          element={
            !token ? (
              <Navigate to="/auth" replace />
            ) : role === 'admin' ? (
              <AdminPage />
            ) : (
              <Navigate to="/chat" replace />
            )
          }
        />
        <Route
          path="*"
          element={<Navigate to={token ? '/chat' : '/auth'} replace />}
        />
      </Routes>
    </BrowserRouter>
  );
}

export default App;
