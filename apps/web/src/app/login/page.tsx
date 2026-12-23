"use client";

import { useState } from "react";
import type { FormEvent } from "react";

type LoginResponse = {
  authenticated?: boolean;
  mfa_required?: boolean;
  mfa_enrollment_required?: boolean;
  challenge_token?: string;
  expires_in_seconds?: number;
  recovery_codes?: string[];
  recovery_codes_warning?: string;
};

type MeResponse = {
  user_id: string;
  username: string;
  must_change_password: boolean;
};

const API_BASE = (process.env.NEXT_PUBLIC_OWEB_API_URL ?? "").replace(/\/$/, "");

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    ...init,
    credentials: "include",
    headers: {
      "Content-Type": "application/json",
      ...init?.headers,
    },
  });
  if (!response.ok) {
    const body = (await response.json().catch(() => null)) as { error?: string } | null;
    throw new Error(body?.error ?? `Permintaan gagal (HTTP ${response.status}).`);
  }
  if (response.status === 204) return undefined as T;
  return (await response.json()) as T;
}

export default function LoginPage() {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [challengeToken, setChallengeToken] = useState("");
  const [step, setStep] = useState<"login" | "mfa" | "enroll" | "password" | "authenticated">("login");
  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [notice, setNotice] = useState("");
  const [code, setCode] = useState("");
  const [provisioningURI, setProvisioningURI] = useState("");
  const [secret, setSecret] = useState("");
  const [recoveryCodes, setRecoveryCodes] = useState<string[]>([]);
  const [rotationCode, setRotationCode] = useState("");
  const [user, setUser] = useState<MeResponse | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [canExecutePlacement, setCanExecutePlacement] = useState(false);
  const [canReadMembers, setCanReadMembers] = useState(false);

  async function handleLogin(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      const result = await request<LoginResponse>("/api/v1/auth/login", {
        method: "POST",
        body: JSON.stringify({ username, password }),
      });
      if (result.mfa_enrollment_required || result.mfa_required) {
        if (!result.challenge_token) throw new Error("Server tidak mengirim token verifikasi.");
        setChallengeToken(result.challenge_token);
        if (result.mfa_enrollment_required) {
          const enrollment = await request<{ secret: string; provisioning_uri: string }>(
            "/api/v1/auth/mfa/enroll/start",
            { method: "POST", body: JSON.stringify({ challenge_token: result.challenge_token }) },
          );
          setSecret(enrollment.secret);
          setProvisioningURI(enrollment.provisioning_uri);
          setStep("enroll");
        } else {
          setStep("mfa");
        }
        return;
      }
      await loadCurrentUser();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Login gagal. Coba lagi.");
    } finally {
      setBusy(false);
    }
  }

  async function loadCurrentUser() {
    const current = await request<MeResponse>("/api/v1/auth/me");
    setUser(current);
    setStep(current.must_change_password ? "password" : "authenticated");
    setPassword("");
    const [placementCapability, memberCapability] = await Promise.allSettled([
      request<{ can_execute: boolean }>("/api/v1/organization/division-placement/capability"),
      request<{ can_read: boolean }>("/api/v1/organization/members/capability"),
    ]);
    setCanExecutePlacement(placementCapability.status === "fulfilled" && placementCapability.value.can_execute);
    setCanReadMembers(memberCapability.status === "fulfilled" && memberCapability.value.can_read);
  }

  async function handleMFA(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      await request<LoginResponse>("/api/v1/auth/mfa/verify", {
        method: "POST",
        body: JSON.stringify(code.trim().length === 6
          ? { challenge_token: challengeToken, code: code.trim() }
          : { challenge_token: challengeToken, recovery_code: code.trim() }),
      });
      await loadCurrentUser();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Verifikasi MFA gagal.");
    } finally {
      setBusy(false);
    }
  }

  async function handleEnrollment(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError("");
    try {
      const result = await request<LoginResponse>("/api/v1/auth/mfa/enroll/confirm", {
        method: "POST",
        body: JSON.stringify({ challenge_token: challengeToken, code }),
      });
      setRecoveryCodes(result.recovery_codes ?? []);
      await loadCurrentUser();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Pendaftaran MFA gagal.");
    } finally {
      setBusy(false);
    }
  }

  async function handlePasswordChange(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError("");
    setNotice("");
    if (newPassword !== confirmPassword) {
      setError("Konfirmasi password baru tidak sama.");
      setBusy(false);
      return;
    }
    if (new TextEncoder().encode(newPassword).length < 12) {
      setError("Password baru minimal 12 byte.");
      setBusy(false);
      return;
    }
    try {
      await request<void>("/api/v1/auth/password/change", {
        method: "POST",
        body: JSON.stringify({ current_password: currentPassword, new_password: newPassword }),
      });
      setUser(null);
      setCurrentPassword("");
      setNewPassword("");
      setConfirmPassword("");
      setPassword("");
      setStep("login");
      setNotice("Password berhasil diganti. Silakan masuk kembali dengan password baru.");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Ganti password gagal.");
    } finally {
      setBusy(false);
    }
  }

  async function handleRecoveryCodeRotation(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const result = await request<{ recovery_codes: string[]; warning: string }>(
        "/api/v1/auth/mfa/recovery-codes/rotate",
        {
          method: "POST",
          body: JSON.stringify({ totp_code: rotationCode.trim() }),
        },
      );
      setRecoveryCodes(result.recovery_codes);
      setRotationCode("");
      setNotice(result.warning);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Rotasi recovery code gagal.");
    } finally {
      setBusy(false);
    }
  }

  async function handleLogout() {
    setBusy(true);
    setError("");
    try {
      await request<void>("/api/v1/auth/logout", { method: "POST", body: "{}" });
      setUser(null);
      setCanExecutePlacement(false);
      setCanReadMembers(false);
      setRecoveryCodes([]);
      setChallengeToken("");
      setCode("");
      setStep("login");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Logout gagal.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="auth-page">
      <section className="auth-card" aria-labelledby="auth-title">
        <a className="auth-brand" href="/">OWEB</a>
        <p className="auth-eyebrow">OSIS SMK Citra Negara Depok</p>
        <h1 id="auth-title">
          {step === "login" && "Masuk ke akun"}
          {step === "mfa" && "Verifikasi dua langkah"}
          {step === "enroll" && "Aktifkan authenticator"}
          {step === "password" && "Ganti password"}
          {step === "authenticated" && "Berhasil masuk"}
        </h1>
        <p className="auth-description">
          {step === "login" && "Gunakan username dan password akun OWEB kamu."}
          {step === "mfa" && "Masukkan kode 6 digit dari aplikasi authenticator."}
          {step === "enroll" && "Tambahkan akun OWEB di aplikasi authenticator, lalu masukkan kode 6 digit."}
          {step === "password" && "Buat password baru untuk melanjutkan. Minimal 12 byte dan berbeda dari password lama."}
          {step === "authenticated" && "Sesi akun kamu sudah aktif."}
        </p>

        {notice && <p className="auth-note" role="status">{notice}</p>}
        {error && <p className="auth-error" role="alert">{error}</p>}

        {step === "login" && (
          <form className="auth-form" onSubmit={handleLogin}>
            <label htmlFor="username">Username</label>
            <input id="username" autoComplete="username" value={username}
              onChange={(event) => setUsername(event.target.value)} required />
            <label htmlFor="password">Password</label>
            <input id="password" type="password" autoComplete="current-password"
              value={password} onChange={(event) => setPassword(event.target.value)} required />
            <button type="submit" disabled={busy}>{busy ? "Memproses…" : "Masuk"}</button>
          </form>
        )}

        {step === "mfa" && (
          <form className="auth-form" onSubmit={handleMFA}>
            <label htmlFor="totp">Kode authenticator atau recovery code</label>
            <input id="totp" autoComplete="one-time-code" value={code}
              onChange={(event) => setCode(event.target.value)} required />
            <button type="submit" disabled={busy || code.trim().length < 6}>
              {busy ? "Memverifikasi…" : "Verifikasi"}
            </button>
          </form>
        )}

        {step === "enroll" && (
          <form className="auth-form" onSubmit={handleEnrollment}>
            <p className="auth-note">URI setup untuk aplikasi authenticator:</p>
            <textarea aria-label="Provisioning URI" readOnly value={provisioningURI} rows={3} />
            <p className="auth-note">Kunci manual: <strong>{secret}</strong></p>
            <label htmlFor="enroll-code">Kode 6 digit</label>
            <input id="enroll-code" inputMode="numeric" autoComplete="one-time-code"
              pattern="[0-9]{6}" maxLength={6} value={code}
              onChange={(event) => setCode(event.target.value)} required />
            <button type="submit" disabled={busy || code.length !== 6}>
              {busy ? "Mengaktifkan…" : "Aktifkan MFA"}
            </button>
          </form>
        )}

        {step === "password" && (
          <form className="auth-form" onSubmit={handlePasswordChange}>
            <label htmlFor="current-password">Password saat ini</label>
            <input id="current-password" type="password" autoComplete="current-password"
              value={currentPassword} onChange={(event) => setCurrentPassword(event.target.value)} required />
            <label htmlFor="new-password">Password baru</label>
            <input id="new-password" type="password" autoComplete="new-password"
              minLength={12} value={newPassword} onChange={(event) => setNewPassword(event.target.value)} required />
            <label htmlFor="confirm-password">Ulangi password baru</label>
            <input id="confirm-password" type="password" autoComplete="new-password"
              minLength={12} value={confirmPassword} onChange={(event) => setConfirmPassword(event.target.value)} required />
            <button type="submit" disabled={busy || !currentPassword || !newPassword || !confirmPassword}>
              {busy ? "Menyimpan…" : "Ganti password"}
            </button>
            {user && !user.must_change_password && (
              <button type="button" className="auth-secondary" onClick={() => { setError(""); setStep("authenticated"); }}>
                Batal
              </button>
            )}
          </form>
        )}

        {step === "authenticated" && user && (
          <div className="auth-form">
            <p className="auth-note">Login sebagai <strong>{user.username}</strong>.</p>
            <a className="home-login-link" href="/organization/member-change-requests">Lihat permintaan perubahan keanggotaan →</a>
            {canReadMembers && (
              <>
                <a className="home-login-link" href="/organization/members">Buka direktori anggota →</a>
                <a className="home-login-link" href="/organization/structure">Lihat struktur organisasi →</a>
              </>
            )}
            {canExecutePlacement && (
              <a className="home-login-link" href="/organization/division-placement">Cari anggota untuk penempatan divisi →</a>
            )}
            <button type="button" className="auth-secondary" onClick={() => { setError(""); setStep("password"); }}>
              Ganti password
            </button>
            {recoveryCodes.length > 0 && (
              <div className="recovery-panel">
                <h2>Simpan recovery codes</h2>
                <p>Kode ini hanya ditampilkan sekali. Simpan di tempat aman dan jangan bagikan.</p>
                <ul>{recoveryCodes.map((item) => <li key={item}>{item}</li>)}</ul>
              </div>
            )}
            <form className="auth-form" onSubmit={handleRecoveryCodeRotation}>
              <h2>Perbarui recovery codes</h2>
              <p className="auth-note">Masukkan kode 6 digit dari aplikasi authenticator. Semua recovery code lama akan langsung tidak berlaku.</p>
              <label htmlFor="rotation-totp">Kode authenticator</label>
              <input id="rotation-totp" inputMode="numeric" autoComplete="one-time-code"
                pattern="[0-9]{6}" maxLength={6} value={rotationCode}
                onChange={(event) => setRotationCode(event.target.value)} required />
              <button type="submit" className="auth-secondary" disabled={busy || rotationCode.length !== 6}>
                {busy ? "Memproses…" : "Rotasi recovery codes"}
              </button>
            </form>
            <button type="button" onClick={handleLogout} disabled={busy}>
              {busy ? "Memproses…" : "Keluar"}
            </button>
          </div>
        )}
      </section>
      <footer className="auth-footer">OWEB · Versi pengembangan</footer>
    </main>
  );
}
