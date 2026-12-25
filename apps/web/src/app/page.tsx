export default function HomePage() {
  return (
    <main className="page">
      <section className="hero" aria-labelledby="page-title">
        <p className="eyebrow">OSIS SMK Citra Negara Depok</p>
        <h1 id="page-title">OWEB</h1>
        <p className="intro">
          Platform informasi dan pengelolaan organisasi sedang dipersiapkan.
        </p>
        <p className="status">
          <span className="status-dot" aria-hidden="true" />
          Fondasi aplikasi berhasil disiapkan
        </p>
        <p><a className="home-login-link" href="/login">Masuk ke OWEB →</a></p>
        <p><a className="home-login-link" href="/bantuan">Buka panduan penggunaan →</a></p>
        <p><a className="home-login-link" href="/operations/finance">Buka Ruang Kerja Finance (perlu login) →</a></p>
      </section>
      <footer className="footer">OWEB · Versi pengembangan</footer>
    </main>
  );
}
