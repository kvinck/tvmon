import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import Layout from "@/components/Layout";
import AimPage from "@/pages/AimPage";
import LineupPage from "@/pages/LineupPage";
import MapPage from "@/pages/MapPage";
import ScanPage from "@/pages/ScanPage";
import StationsPage from "@/pages/StationsPage";
import WatchPage from "@/pages/WatchPage";

const queryClient = new QueryClient({
  defaultOptions: {
    queries: { retry: 1, refetchOnWindowFocus: true },
  },
});

export default function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <Routes>
          <Route element={<Layout />}>
            <Route index element={<Navigate to="/stations" replace />} />
            <Route path="stations/:freqHz?" element={<StationsPage />} />
            <Route path="scan" element={<ScanPage />} />
            <Route path="aim" element={<AimPage />} />
            <Route path="map" element={<MapPage />} />
            <Route path="lineup" element={<LineupPage />} />
            <Route path="watch/:vchannel?" element={<WatchPage />} />
            <Route path="*" element={<Navigate to="/stations" replace />} />
          </Route>
        </Routes>
      </BrowserRouter>
    </QueryClientProvider>
  );
}
