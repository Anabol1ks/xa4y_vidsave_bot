import React from "react"
import { createRoot } from "react-dom/client"
import "@fontsource-variable/geist"
import "./styles.css"
import App from "./App"
import {QueryClient,QueryClientProvider} from "@tanstack/react-query"
const client=new QueryClient({defaultOptions:{queries:{retry:false,refetchOnWindowFocus:true,gcTime:60000},mutations:{retry:false}}})
createRoot(document.getElementById("root")!).render(<React.StrictMode><QueryClientProvider client={client}><App /></QueryClientProvider></React.StrictMode>)
