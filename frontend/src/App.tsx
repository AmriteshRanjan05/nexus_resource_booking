import { BrowserRouter, Route, Routes } from "react-router-dom";
import { AppShell } from "./components/layout/AppShell";
import { StatusPage } from "./pages/StatusPage";

export function App() {
  return (
    <BrowserRouter>
      <AppShell>
        <Routes>
          <Route path="*" element={<StatusPage />} />
        </Routes>
      </AppShell>
    </BrowserRouter>
  );
}

export default App;
