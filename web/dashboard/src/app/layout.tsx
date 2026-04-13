import type { Metadata } from "next";
import { Inter } from "next/font/google";

import { Sidebar } from "@/components/Sidebar";
import { Providers } from "@/lib/providers";

import "./globals.css";

const inter = Inter({ subsets: ["latin"], display: "swap" });

export const metadata: Metadata = {
  title: "WorkerGraph Dashboard",
  description: "Operational dashboard for queues, workers, incidents, and policies.",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en" className="dark">
      <body className={`${inter.className} bg-slate-950 text-slate-100 antialiased`}>
        <Providers>
          <div className="min-h-screen bg-[radial-gradient(circle_at_top,_rgba(34,211,238,0.08),_transparent_30%),linear-gradient(to_bottom,#020617,#020617)]">
            <Sidebar />
            <div className="md:pl-72">
              <main className="mx-auto min-h-screen max-w-7xl px-4 py-6 sm:px-6 md:px-8 md:py-8">{children}</main>
            </div>
          </div>
        </Providers>
      </body>
    </html>
  );
}
