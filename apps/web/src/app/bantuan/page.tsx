const guides = [
  {
    id: "login",
    title: "Masuk dan keamanan akun",
    summary: "Cara memulai sesi OWEB dan menjaga akun tetap aman.",
    steps: [
      "Buka halaman Masuk, lalu gunakan username dan password akun internal.",
      "Jika akun mewajibkan MFA, buka aplikasi authenticator dan masukkan kode yang sedang berlaku.",
      "Simpan recovery codes di tempat pribadi yang aman. Jangan bagikan password, kode MFA, atau recovery code kepada siapa pun.",
      "Jika kehilangan akses MFA, ikuti proses pemulihan resmi melalui pihak berwenang; jangan membuat akun pengganti."
    ],
    href: "/login",
    link: "Buka halaman masuk"
  },
  {
    id: "proker",
    title: "Program kerja (Proker)",
    summary: "Menemukan program kerja dan membuka detail operasional.",
    steps: [
      "Masuk ke OWEB, lalu buka daftar Proker.",
      "Pilih periode dan program kerja yang memang tersedia bagi akun Anda.",
      "Gunakan detail Proker untuk melihat aktivitas, tugas, milestone, dan informasi yang diizinkan.",
      "Aksi perubahan atau persetujuan hanya tersedia jika izin akun dan status program mengizinkannya."
    ],
    href: "/operations/prokers",
    link: "Buka daftar Proker"
  },
  {
    id: "divisi",
    title: "Ruang kerja divisi",
    summary: "Melihat ringkasan Proker dan kesiapan kegiatan dari sumber operasional.",
    steps: [
      "Buka Ruang Kerja Divisi untuk melihat divisi dan Proker yang dapat diakses.",
      "Pilih divisi atau Proker untuk mempersempit daftar.",
      "Gunakan Portofolio Aktivitas untuk menelusuri aktivitas, tugas, dan milestone yang sumbernya dapat Anda baca.",
      "Gunakan Kesiapan Kegiatan untuk melihat kebutuhan dan rundown yang diizinkan. Data yang ditolak API tidak ditampilkan melalui jalur alternatif."
    ],
    href: "/operations/divisions",
    link: "Buka ruang kerja divisi"
  },
  {
    id: "finance",
    title: "Ruang kerja Finance",
    summary: "Navigasi anggaran, permintaan dana, buku kas, dan laporan.",
    steps: [
      "Buka Ruang Kerja Keuangan, lalu pilih modul yang sesuai dengan tugas Anda.",
      "Anggaran digunakan untuk melihat atau mengelola rencana sesuai izin; permintaan dana mengikuti tahapan workflow yang berlaku.",
      "Buku kas menampilkan transaksi yang dapat diakses. Transaksi yang sudah diposting tidak diedit diam-diam; koreksi dilakukan melalui transaksi pembalik sesuai kewenangan.",
      "Laporan menyediakan tampilan dan ekspor sesuai izin. File PDF saat ini dibuat melalui fitur cetak/simpan sebagai PDF pada browser."
    ],
    href: "/operations/finance",
    link: "Buka ruang kerja Finance"
  },
  {
    id: "sekretariat",
    title: "Administrasi sekretariat",
    summary: "Mengakses register surat dan dokumen administrasi.",
    steps: [
      "Buka Ruang Kerja Sekretariat.",
      "Pilih register atau dokumen yang tersedia untuk akun Anda.",
      "Ikuti validasi nomor referensi dan periode pada formulir; jangan mengarang nomor surat atau mengubah catatan yang sudah menjadi riwayat.",
      "Jika tombol tindakan tidak tersedia, periksa kewenangan dan status periode melalui pembina atau pengurus yang berwenang."
    ],
    href: "/operations/secretariat",
    link: "Buka ruang kerja sekretariat"
  },
  {
    id: "anggota",
    title: "Data anggota dan perubahan data",
    summary: "Melihat data anggota dan memantau pengajuan perubahan yang menjadi hak akses Anda.",
    steps: [
      "Buka direktori anggota hanya jika akun Anda memiliki izin baca.",
      "Pilih anggota untuk melihat detail yang diizinkan pada periode aktif.",
      "Riwayat periode arsip memiliki jalur baca tersendiri dan tidak mengubah status anggota saat ini.",
      "Pengajuan perubahan data tetap mengikuti pemisahan pengaju dan penyetuju. Riwayat pribadi hanya menampilkan pengajuan milik akun yang sedang masuk."
    ],
    href: "/organization/members",
    link: "Buka direktori anggota"
  }
];

export default function HelpGuidePage() {
  return (
    <main className="auth-page guide-page">
      <section className="auth-card guide-card" aria-labelledby="guide-title">
        <a className="auth-brand" href="/">OWEB</a>
        <p className="auth-eyebrow">Pusat bantuan · Panduan penggunaan</p>
        <h1 id="guide-title">Panduan menggunakan OWEB</h1>
        <p className="auth-description">
          Panduan singkat untuk membantu Anda menemukan dan menggunakan fitur OWEB.
          Ini adalah petunjuk penggunaan aplikasi, bukan pelatihan bersertifikat.
        </p>
        <nav className="guide-index" aria-label="Daftar panduan">
          <h2>Topik panduan</h2>
          <ul>
            {guides.map((guide) => <li key={guide.id}><a href={"#"+guide.id}>{guide.title}</a></li>)}
          </ul>
        </nav>
        <div className="guide-list">
          {guides.map((guide) => (
            <details className="guide-item" id={guide.id} key={guide.id}>
              <summary>
                <span className="guide-item-title">{guide.title}</span>
                <span className="guide-item-summary">{guide.summary}</span>
              </summary>
              <ol>
                {guide.steps.map((step, index) => <li key={index}>{step}</li>)}
              </ol>
              <a className="guide-link" href={guide.href}>{guide.link} →</a>
            </details>
          ))}
        </div>
        <aside className="guide-note" aria-label="Catatan akses">
          <h2>Catatan akses dan privasi</h2>
          <p>
            Halaman internal memerlukan sesi masuk dan tetap memeriksa izin pada server.
            Melihat tautan tidak berarti akun memiliki akses. Jangan membagikan tangkapan
            layar atau berkas yang berisi data anggota, keuangan, maupun dokumen internal
            kepada pihak yang tidak berwenang.
          </p>
        </aside>
        <p className="guide-back"><a href="/">← Kembali ke beranda OWEB</a></p>
      </section>
      <footer className="auth-footer">OWEB · Panduan penggunaan</footer>
    </main>
  );
}
