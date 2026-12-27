import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { AdminBuilderPage } from "./pages/AdminBuilderPage";
import { HomePage } from "./pages/HomePage";
import { PublicMapPage } from "./pages/PublicMapPage";

export function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/" element={<HomePage />} />
        <Route path="/admin/venues/:id" element={<AdminBuilderPage />} />
        <Route path="/v/:slug" element={<PublicMapPage />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </BrowserRouter>
  );
}

export default App;
