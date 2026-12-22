import { AppShell } from "@/components/AppShell"
import { ProfileProvider } from "@/lib/ProfileContext"
import { ThemeProvider } from "next-themes"
import localFont from "next/font/local"
import "./globals.css"

const geist = localFont({
  src: "./fonts/GeistVF.woff",
  variable: "--font-geist",
  display: "swap",
})

export const metadata = {
  title: "TransitOps Telematics & Fleet Intelligence",
  description: "Enterprise fleet intelligence, real-time dispatch, and telemetry.",
}

export default function RootLayout({
  children,
}: {
  children: React.ReactNode
}) {
  return (
    <html lang="en" className="h-full" suppressHydrationWarning>
      <body
        className={`${geist.variable} h-full bg-canvas font-sans text-foreground antialiased`}
      >
        <ThemeProvider
          defaultTheme="light"
          disableTransitionOnChange
          attribute="class"
        >
          <ProfileProvider>
            <AppShell>{children}</AppShell>
          </ProfileProvider>
        </ThemeProvider>
      </body>
    </html>
  )
}
