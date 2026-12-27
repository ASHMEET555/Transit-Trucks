"use client"

import React, {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
} from "react"
import { ApiError, getMeRequest, loginRequest, logoutRequest } from "@/lib/api"

async function loadSessionProfile() {
  for (let attempt = 0; attempt < 5; attempt++) {
    try {
      return await getMeRequest()
    } catch (err) {
      if (err instanceof ApiError && err.status === 429 && attempt < 4) {
        await new Promise((resolve) => setTimeout(resolve, 1500))
        continue
      }
      throw err
    }
  }
  throw new Error("Session lookup stayed rate limited.")
}

export interface Profile {
  id: string
  name: string
  email: string
  initials: string
  role: string
  driver_license?: string
}

interface ProfileContextType {
  currentProfile: Profile | null
  token: string | null
  isAuthenticated: boolean
  isLoaded: boolean
  login: (email: string, password: string, extra?: { workspace?: string; company?: string; expected_role?: string }) => Promise<void>
  logout: () => void
}

const ProfileContext = createContext<ProfileContextType | undefined>(undefined)

function profileFromUser(user: { id?: string; email: string; role: string; driver_license?: string }): Profile {
  const local = user.email.split("@")[0] || "User"
  return {
    id: user.id || user.email,
    name: local,
    email: user.email,
    initials: (local.length >= 2 ? local.slice(0, 2) : local).toUpperCase(),
    role: user.role,
    driver_license: user.driver_license,
  }
}

export function ProfileProvider({ children }: { children: React.ReactNode }) {
  const [currentProfile, setCurrentProfile] = useState<Profile | null>(null)
  const [isLoaded, setIsLoaded] = useState(false)

  useEffect(() => {
    loadSessionProfile()
      .then((user) => {
        setCurrentProfile(profileFromUser(user))
      })
      .catch(() => {
        setCurrentProfile(null)
      })
      .finally(() => {
        setIsLoaded(true)
      })
  }, [])

  const login = useCallback(async (email: string, password: string, extra?: { workspace?: string; company?: string; expected_role?: string }) => {
    await loginRequest(email.trim(), password, extra)
    const user = await loadSessionProfile()
    setCurrentProfile(profileFromUser(user))
  }, [])

  const logout = useCallback(async () => {
    try {
      await logoutRequest()
    } catch {
      // ignore
    }
    setCurrentProfile(null)
    if (typeof window !== "undefined") {
      window.location.href = "/login"
    }
  }, [])

  const value = useMemo(
    () => ({
      currentProfile,
      token: null,
      isAuthenticated: Boolean(currentProfile),
      isLoaded,
      login,
      logout,
    }),
    [currentProfile, isLoaded, login, logout],
  )

  return (
    <ProfileContext.Provider value={value}>{children}</ProfileContext.Provider>
  )
}

export function useProfile() {
  const context = useContext(ProfileContext)
  if (!context) {
    throw new Error("useProfile must be used within a ProfileProvider")
  }
  return context
}
