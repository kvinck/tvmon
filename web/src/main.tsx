import { localStorageColorSchemeManager, MantineProvider } from "@mantine/core";
import React from "react";
import ReactDOM from "react-dom/client";
import App from "./App";
import { COLOR_SCHEME_STORAGE_KEY, cssVariablesResolver, theme } from "./theme";

import "@mantine/core/styles.css";
import "@mantine/charts/styles.css";
import "@xyflow/react/dist/style.css";
import "leaflet/dist/leaflet.css";
import "@fontsource-variable/geist";
import "./shadcn/styles.css";
import "./style.css";

const container = document.getElementById("root");
if (!container) {
  throw new Error("No root element found");
}

ReactDOM.createRoot(container).render(
  <React.StrictMode>
    <MantineProvider
      theme={theme}
      cssVariablesResolver={cssVariablesResolver}
      defaultColorScheme="auto"
      colorSchemeManager={localStorageColorSchemeManager({ key: COLOR_SCHEME_STORAGE_KEY })}
    >
      <App />
    </MantineProvider>
  </React.StrictMode>,
);
