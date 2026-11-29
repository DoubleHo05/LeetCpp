import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "LeeTKOB",
  description: "C++ lab submissions and TA constraint reviews",
};

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html lang="en">
      <body>{children}</body>
    </html>
  );
}
