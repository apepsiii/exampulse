const state = {
  user: null,
  classes: [],
  users: [],
  masterStudents: [],
  exams: [],
  currentExam: null,
};

const $ = (id) => document.getElementById(id);

function escapeHtml(str) {
  return String(str ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

function showToast(msg, type = 'success') {
  const el = $('toast');
  el.textContent = msg;
  el.className = 'fixed top-4 right-4 z-50 max-w-md rounded-xl px-4 py-3 text-sm font-medium shadow-lg border ';
  if (type === 'error') {
    el.className += 'bg-rose-50 text-rose-800 border-rose-200';
  } else if (type === 'warning') {
    el.className += 'bg-amber-50 text-amber-800 border-amber-200';
  } else {
    el.className += 'bg-emerald-50 text-emerald-800 border-emerald-200';
  }
  el.classList.remove('hidden');
  clearTimeout(showToast._timer);
  showToast._timer = setTimeout(() => el.classList.add('hidden'), 3500);
}

async function api(url, opts = {}) {
  const res = await fetch(url, {
    credentials: 'same-origin',
    ...opts,
  });
  const isJSON = (res.headers.get('content-type') || '').includes('application/json');
  const data = isJSON ? await res.json() : null;
  if (!res.ok) {
    throw new Error((data && data.error) || `Request failed (${res.status})`);
  }
  return data;
}

// --- Auth & Navigation ---

async function bootstrap() {
  try {
    const data = await api('/api/me');
    setAuthenticated(data.user);
  } catch {
    $('login-view').classList.remove('hidden');
    $('app-view').classList.add('hidden');
  }
}

function setAuthenticated(user) {
  state.user = user;
  $('user-name').textContent = user.name;
  $('user-role').textContent = user.role;
  $('login-view').classList.add('hidden');
  $('app-view').classList.remove('hidden');

  if (user.role === 'admin') {
    $('nav-master-btn').classList.remove('hidden');
  } else {
    $('nav-master-btn').classList.add('hidden');
  }

  switchSection('dashboard');
  loadInitialData();
}

async function loadInitialData() {
  await Promise.all([loadClasses(), loadExams()]);
  if (state.user.role === 'admin') {
    await loadUsers();
  }
}

function switchSection(name) {
  ['dashboard', 'create', 'master'].forEach((sec) => {
    const el = $(`section-${sec}`);
    if (el) el.classList.toggle('hidden', sec !== name);
  });
  document.querySelectorAll('.nav-btn').forEach((btn) => {
    const active = btn.dataset.nav === name;
    btn.className = `nav-btn px-3.5 py-1.5 rounded-lg text-sm font-semibold transition ${
      active ? 'bg-indigo-50 text-indigo-700' : 'text-slate-600 hover:bg-slate-100'
    }`;
    if (btn.id === 'nav-master-btn' && state.user?.role !== 'admin') {
      btn.classList.add('hidden');
    }
  });
}

// --- Classes & Master Data ---

async function loadClasses() {
  const data = await api('/api/classes');
  state.classes = data.classes || [];
  renderClassSelects();
  if (state.user?.role === 'admin') {
    renderMasterClasses();
  }
}

function renderClassSelects() {
  const options = state.classes.length
    ? state.classes.map((c) => `<option value="${c.id}">${escapeHtml(c.name)} (${escapeHtml(c.academic_year)}) — ${c.student_count} siswa</option>`).join('')
    : '<option value="">Belum ada kelas</option>';

  ['template-class-select', 'gen-class-id', 'master-student-class-select'].forEach((id) => {
    const el = $(id);
    if (!el) return;
    const prevValue = el.value;
    el.innerHTML = options;
    if (prevValue && state.classes.some((c) => String(c.id) === prevValue)) {
      el.value = prevValue;
    }
  });

  if (state.user?.role === 'admin' && state.classes.length) {
    loadMasterStudents($('master-student-class-select').value);
  }
}

function renderMasterClasses() {
  const container = $('master-classes-list');
  if (!state.classes.length) {
    container.innerHTML = '<p class="text-xs text-slate-400 py-3">Belum ada kelas.</p>';
    return;
  }
  container.innerHTML = state.classes
    .map(
      (c) => `
      <div class="py-2.5 flex items-center justify-between gap-2">
        <div>
          <span class="font-semibold text-slate-800">${escapeHtml(c.name)}</span>
          <span class="text-xs text-slate-400 ml-2">${escapeHtml(c.academic_year)} &bull; ${c.student_count} siswa</span>
        </div>
        <div class="flex items-center gap-3 shrink-0">
          <button type="button" data-action="edit-class" data-id="${c.id}" class="text-xs text-indigo-600 hover:underline font-medium">Edit</button>
          <button type="button" data-action="delete-class" data-id="${c.id}" class="text-xs text-rose-600 hover:underline font-medium">Hapus</button>
        </div>
      </div>`
    )
    .join('');
}

async function editClass(id) {
  const cls = state.classes.find((c) => c.id === id);
  if (!cls) return;
  const newName = prompt('Nama kelas:', cls.name);
  if (newName === null) return;
  const newYear = prompt('Tahun ajaran:', cls.academic_year);
  if (newYear === null) return;

  if (!newName.trim() || !newYear.trim()) {
    return showToast('Nama kelas dan tahun ajaran wajib diisi', 'error');
  }
  try {
    await api(`/api/admin/classes/${id}`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: newName.trim(), academic_year: newYear.trim() }),
    });
    showToast('Kelas diperbarui');
    await loadClasses();
  } catch (err) {
    showToast(err.message, 'error');
  }
}

async function deleteClass(id) {
  if (!confirm('Hapus kelas ini?')) return;
  try {
    await api(`/api/admin/classes/${id}`, { method: 'DELETE' });
    showToast('Kelas dihapus');
    await loadClasses();
  } catch (err) {
    showToast(err.message, 'error');
  }
}

async function loadMasterStudents(classID) {
  if (!classID) {
    state.masterStudents = [];
    $('master-students-tbody').innerHTML = '';
    return;
  }
  const data = await api(`/api/classes/${classID}/students`);
  const students = data.students || [];
  state.masterStudents = students;
  const tbody = $('master-students-tbody');
  if (!students.length) {
    tbody.innerHTML = '<tr><td colspan="4" class="px-4 py-6 text-center text-xs text-slate-400">Belum ada siswa di kelas ini.</td></tr>';
    return;
  }
  tbody.innerHTML = students
    .map(
      (s, idx) => `
      <tr>
        <td class="px-4 py-2 text-slate-400">${idx + 1}</td>
        <td class="px-4 py-2 font-mono text-xs">${escapeHtml(s.nis || '-')}</td>
        <td class="px-4 py-2 font-medium text-slate-800">${escapeHtml(s.full_name)}</td>
        <td class="px-4 py-2 text-right space-x-3">
          <button type="button" data-action="edit-student" data-id="${s.id}" class="text-xs text-indigo-600 hover:underline">Edit</button>
          <button type="button" data-action="delete-student" data-id="${s.id}" class="text-xs text-rose-600 hover:underline">Hapus</button>
        </td>
      </tr>`
    )
    .join('');
}

async function editStudent(id) {
  const st = state.masterStudents.find((s) => s.id === id);
  if (!st) return;
  const newName = prompt('Nama lengkap siswa:', st.full_name);
  if (newName === null) return;
  const newNIS = prompt('NIS (opsional):', st.nis || '');
  if (newNIS === null) return;

  if (!newName.trim()) {
    return showToast('Nama siswa tidak boleh kosong', 'error');
  }
  try {
    await api(`/api/admin/students/${id}`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        nis: newNIS.trim(),
        full_name: newName.trim(),
        is_active: st.is_active,
      }),
    });
    showToast('Data siswa diperbarui');
    await loadClasses();
  } catch (err) {
    showToast(err.message, 'error');
  }
}

async function deleteStudent(id) {
  if (!confirm('Hapus siswa ini?')) return;
  try {
    await api(`/api/admin/students/${id}`, { method: 'DELETE' });
    showToast('Siswa dihapus');
    await loadClasses();
  } catch (err) {
    showToast(err.message, 'error');
  }
}

async function loadUsers() {
  const data = await api('/api/admin/users');
  const users = data.users || [];
  state.users = users;
  $('master-users-list').innerHTML = users
    .map(
      (u) => `
      <div class="py-2.5 flex items-center justify-between gap-2">
        <div>
          <div class="font-semibold text-slate-800">${escapeHtml(u.name)} <span class="text-[11px] uppercase px-2 py-0.5 rounded-full bg-slate-100 text-slate-600 ml-1">${escapeHtml(u.role)}</span></div>
          <div class="text-xs text-slate-400">${escapeHtml(u.email)}</div>
        </div>
        <button type="button" data-action="reset-pw" data-id="${u.id}" class="text-xs text-indigo-600 hover:underline font-medium">Reset Password</button>
      </div>`
    )
    .join('');
}

async function resetUserPassword(id) {
  const user = state.users.find((u) => u.id === id);
  const label = user ? user.name : `ID ${id}`;
  const pw = prompt(`Masukkan password baru untuk ${label} (min 6 karakter):`);
  if (!pw) return;
  try {
    await api(`/api/admin/users/${id}/reset-password`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ password: pw }),
    });
    showToast('Password berhasil diperbarui');
  } catch (err) {
    showToast(err.message, 'error');
  }
}

// --- Exams & Bento Dashboard ---

function showDashboardWarnings(warnings) {
  const banner = $('dashboard-warnings');
  const content = $('dashboard-warnings-content');
  if (!warnings || !warnings.length) {
    banner.classList.add('hidden');
    content.innerHTML = '';
    return;
  }
  content.innerHTML = `<strong>Peringatan Proses Unggah (${warnings.length}):</strong><ul class="list-disc pl-4 space-y-0.5">${warnings
    .map((w) => `<li>${escapeHtml(w)}</li>`)
    .join('')}</ul>`;
  banner.classList.remove('hidden');
}

async function loadExams(selectExamID = null) {
  const data = await api('/api/exams');
  state.exams = data.exams || [];

  const select = $('exam-select');
  if (!state.exams.length) {
    state.currentExam = null;
    select.innerHTML = '<option value="">Belum ada ujian</option>';
    $('dashboard-empty').classList.remove('hidden');
    $('dashboard-content').classList.add('hidden');
    $('exam-actions').classList.add('hidden');
    return;
  }

  $('dashboard-empty').classList.add('hidden');
  select.innerHTML = state.exams
    .map((e) => `<option value="${e.id}">${escapeHtml(e.title)} — ${escapeHtml(e.class_name)} (${escapeHtml(e.subject)})</option>`)
    .join('');

  const targetID = selectExamID || state.exams[0].id;
  select.value = String(targetID);
  await loadExamDetail(targetID);
}

async function loadExamDetail(examID) {
  const data = await api(`/api/exams/${examID}`);
  state.currentExam = data;

  $('dashboard-content').classList.remove('hidden');
  $('exam-actions').classList.remove('hidden');

  const ex = data.exam;
  const sum = data.summary;

  $('exam-meta-badge').textContent = `${ex.total_questions} Soal • PG ${ex.pg_weight}% / Esai ${ex.essay_weight}%`;
  $('export-btn').href = `/api/exams/${ex.id}/export`;

  renderKPIs(ex, sum);
  renderDifficultyBars(sum, ex.total_questions);
  renderSmartInsights(data.smart_insights || []);
  renderStudentResults(data.results || [], ex);
  renderItemAnalyses(data.item_analyses || []);
}

function renderKPIs(ex, sum) {
  $('kpi-avg').textContent = sum.average_score.toFixed(1);
  $('kpi-minmax').textContent = `Min: ${sum.lowest_score.toFixed(1)} • Max: ${sum.highest_score.toFixed(1)}`;
  $('kpi-kkm').textContent = ex.kkm;
  $('kpi-passrate').textContent = `${sum.pass_rate_percent.toFixed(0)}%`;
  $('kpi-passcount').textContent = `${sum.passed_count} Tuntas • ${sum.remedial_count} Remedial`;
  $('kpi-kr20').textContent = ex.reliability_score.toFixed(2);
  $('kpi-kr20-label').textContent = `${sum.reliability_label} (Konsistensi internal PG)`;
}

function renderDifficultyBars(sum, total) {
  const t = Math.max(total, 1);
  const rows = [
    { label: 'Mudah (P > 0.70)', count: sum.easy_count, color: 'bg-emerald-500' },
    { label: 'Sedang (0.30 - 0.70)', count: sum.medium_count, color: 'bg-indigo-500' },
    { label: 'Sukar (P < 0.30)', count: sum.hard_count, color: 'bg-rose-500' },
  ];
  $('difficulty-bars').innerHTML = rows
    .map((r) => {
      const pct = Math.round((r.count / t) * 100);
      return `
      <div>
        <div class="flex justify-between text-xs font-semibold text-slate-600 mb-1">
          <span>${r.label}</span>
          <span>${r.count} soal (${pct}%)</span>
        </div>
        <div class="w-full h-2.5 rounded-full bg-slate-100 overflow-hidden">
          <div class="h-full ${r.color} rounded-full transition-all" style="width: ${pct}%"></div>
        </div>
      </div>`;
    })
    .join('');
}

function renderSmartInsights(insights) {
  $('insight-count').textContent = `${insights.length} Soal`;
  const container = $('smart-insight-list');
  if (!insights.length) {
    container.innerHTML = '<div class="rounded-xl bg-emerald-50 text-emerald-700 px-3.5 py-3 text-xs font-medium">Semua butir soal berstatus VALID. Tidak ada soal yang perlu direvisi.</div>';
    return;
  }
  container.innerHTML = insights
    .map((it) => {
      const badge =
        it.status_flag === 'ANULIR'
          ? 'bg-rose-100 text-rose-700'
          : 'bg-amber-100 text-amber-800';
      return `
      <div class="rounded-xl border border-slate-100 bg-slate-50/70 px-3.5 py-2.5 flex items-center justify-between gap-3">
        <div>
          <span class="font-bold text-slate-800">Soal No. ${it.question_number}</span>
          <span class="text-xs text-slate-500 ml-2">P = ${it.difficulty_index.toFixed(2)} (${escapeHtml(it.difficulty_category)}) &bull; D = ${it.discrimination_index.toFixed(2)} (${escapeHtml(it.discrimination_category)})</span>
        </div>
        <span class="text-[11px] font-bold px-2 py-0.5 rounded-md ${badge}">${escapeHtml(it.status_flag)}</span>
      </div>`;
    })
    .join('');
}

function renderStudentResults(results, ex) {
  const tbody = $('students-table-body');
  tbody.innerHTML = results
    .map(
      (r, idx) => `
      <tr class="hover:bg-slate-50/70" id="student-row-${r.student_id}">
        <td class="px-4 py-2.5 text-slate-400">${idx + 1}</td>
        <td class="px-4 py-2.5 font-semibold text-slate-800">${escapeHtml(r.full_name)}</td>
        <td class="px-4 py-2.5 text-center text-slate-600">${r.correct_count}/${ex.total_questions}</td>
        <td class="px-4 py-2.5 text-right font-medium">${r.pg_score.toFixed(1)}</td>
        <td class="px-4 py-2.5 text-center">
          <input type="number" min="0" max="100" step="0.5" value="${r.essay_score}"
                 data-student-id="${r.student_id}"
                 class="essay-input w-20 text-center rounded-lg border border-slate-200 px-2 py-1 text-sm font-semibold focus:outline-none focus:ring-2 focus:ring-indigo-500" />
        </td>
        <td class="px-4 py-2.5 text-right font-bold text-slate-900 final-score-cell">${r.final_score.toFixed(1)}</td>
        <td class="px-4 py-2.5 text-center status-cell">${renderStatusBadge(r.is_passed)}</td>
        <td class="px-4 py-2.5 text-center">
          <button type="button" data-action="view-answers" data-id="${r.student_id}" class="text-xs font-semibold text-indigo-600 hover:underline">Lihat</button>
        </td>
      </tr>`
    )
    .join('');

  document.querySelectorAll('.essay-input').forEach((input) => {
    input.addEventListener('change', (e) => saveEssayScore(e.target));
    input.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') {
        e.target.blur();
      }
    });
  });
}

function renderStatusBadge(isPassed) {
  return isPassed
    ? '<span class="px-2.5 py-0.5 rounded-full text-[11px] font-bold bg-emerald-100 text-emerald-700">TUNTAS</span>'
    : '<span class="px-2.5 py-0.5 rounded-full text-[11px] font-bold bg-rose-100 text-rose-700">REMEDIAL</span>';
}

async function saveEssayScore(input) {
  const studentID = Number(input.dataset.studentId);
  const val = Number(input.value);
  if (input.value.trim() === '' || Number.isNaN(val) || val < 0 || val > 100) {
    showToast('Nilai esai harus antara 0 dan 100', 'error');
    return;
  }

  const ex = state.currentExam.exam;
  try {
    const updated = await api(`/api/exams/${ex.id}/results/${studentID}/essay`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ essay_score: val }),
    });

    const row = $(`student-row-${studentID}`);
    if (row) {
      row.querySelector('.final-score-cell').textContent = updated.final_score.toFixed(1);
      row.querySelector('.status-cell').innerHTML = renderStatusBadge(updated.is_passed);
    }

    const item = state.currentExam.results.find((r) => r.student_id === studentID);
    if (item) {
      item.essay_score = updated.essay_score;
      item.final_score = updated.final_score;
      item.is_passed = updated.is_passed;
    }
    recalculateLocalKPIs();
    showToast('Nilai esai tersimpan');
  } catch (err) {
    showToast(err.message, 'error');
  }
}

function recalculateLocalKPIs() {
  const results = state.currentExam.results;
  const ex = state.currentExam.exam;
  if (!results.length) return;

  let sum = 0;
  let max = results[0].final_score;
  let min = results[0].final_score;
  let passed = 0;

  for (const r of results) {
    sum += r.final_score;
    if (r.final_score > max) max = r.final_score;
    if (r.final_score < min) min = r.final_score;
    if (r.is_passed) passed++;
  }

  const total = results.length;
  state.currentExam.summary.average_score = sum / total;
  state.currentExam.summary.highest_score = max;
  state.currentExam.summary.lowest_score = min;
  state.currentExam.summary.passed_count = passed;
  state.currentExam.summary.remedial_count = total - passed;
  state.currentExam.summary.pass_rate_percent = (passed / total) * 100;

  renderKPIs(ex, state.currentExam.summary);
}

function renderItemAnalyses(items) {
  const tbody = $('items-table-body');
  tbody.innerHTML = items
    .map((it) => {
      let dist = {};
      try {
        dist = JSON.parse(it.distractor_stats);
      } catch {}
      const distPills = ['A', 'B', 'C', 'D', 'E', 'EMPTY']
        .filter((k) => dist[k] !== undefined && (k !== 'EMPTY' || dist[k] > 0))
        .map((k) => {
          const isKey = k === it.correct_key;
          const cls = isKey ? 'bg-emerald-100 text-emerald-800 font-bold' : 'bg-slate-100 text-slate-600';
          return `<span class="inline-block px-1.5 py-0.5 rounded text-[11px] mr-1 ${cls}">${escapeHtml(k)}:${dist[k]}</span>`;
        })
        .join('');

      const flagCls =
        it.status_flag === 'VALID'
          ? 'bg-emerald-100 text-emerald-700'
          : it.status_flag === 'ANULIR'
          ? 'bg-rose-100 text-rose-700'
          : 'bg-amber-100 text-amber-800';

      return `
      <tr class="hover:bg-slate-50/70">
        <td class="px-4 py-2.5 text-center font-bold">${it.question_number}</td>
        <td class="px-4 py-2.5 text-center font-mono font-bold text-indigo-700">${escapeHtml(it.correct_key)}</td>
        <td class="px-4 py-2.5 text-right font-mono">${it.difficulty_index.toFixed(2)}</td>
        <td class="px-4 py-2.5">${escapeHtml(it.difficulty_category)}</td>
        <td class="px-4 py-2.5 text-right font-mono">${it.discrimination_index.toFixed(2)}</td>
        <td class="px-4 py-2.5">${escapeHtml(it.discrimination_category)}</td>
        <td class="px-4 py-2.5">${distPills}</td>
        <td class="px-4 py-2.5 text-center"><span class="px-2 py-0.5 rounded text-[11px] font-bold ${flagCls}">${escapeHtml(it.status_flag)}</span></td>
      </tr>`;
    })
    .join('');
}

function openAnswerModal(studentID) {
  const ex = state.currentExam.exam;
  const student = state.currentExam.results.find((r) => r.student_id === studentID);
  if (!student) return;

  $('modal-student-name').textContent = student.full_name;
  $('modal-student-meta').textContent = `Benar ${student.correct_count}/${ex.total_questions} • Skor PG: ${student.pg_score.toFixed(1)} • Nilai Akhir: ${student.final_score.toFixed(1)}`;

  const key = Array.from(ex.answer_key);
  const ans = Array.from(student.raw_answers);
  let html = '';
  for (let i = 0; i < key.length; i++) {
    const k = key[i];
    const a = ans[i] || '-';
    const ok = a === k;
    html += `
      <div class="rounded-xl border p-2 text-center ${ok ? 'bg-emerald-50 border-emerald-200 text-emerald-800' : 'bg-rose-50 border-rose-200 text-rose-800'}">
        <div class="text-[10px] font-semibold opacity-70">#${i + 1}</div>
        <div class="text-sm font-extrabold">${escapeHtml(a)}</div>
        <div class="text-[10px]">Kunci: ${escapeHtml(k)}</div>
      </div>`;
  }
  $('modal-answer-grid').innerHTML = html;
  $('answer-modal').classList.remove('hidden');
}

function closeAnswerModal() {
  $('answer-modal').classList.add('hidden');
}

// --- Event Listeners ---

document.addEventListener('DOMContentLoaded', () => {
  $('login-form').addEventListener('submit', async (e) => {
    e.preventDefault();
    try {
      const data = await api('/api/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          email: $('login-email').value,
          password: $('login-password').value,
        }),
      });
      setAuthenticated(data.user);
      showToast(`Selamat datang, ${data.user.name}`);
    } catch (err) {
      showToast(err.message, 'error');
    }
  });

  $('logout-btn').addEventListener('click', async () => {
    try {
      await api('/api/logout', { method: 'POST' });
    } catch {}
    state.user = null;
    state.classes = [];
    state.users = [];
    state.masterStudents = [];
    state.exams = [];
    state.currentExam = null;
    showDashboardWarnings([]);
    $('app-view').classList.add('hidden');
    $('login-view').classList.remove('hidden');
  });

  $('dismiss-warnings-btn').addEventListener('click', () => showDashboardWarnings([]));

  // Event delegation for dynamic action buttons (XSS-safe)
  document.addEventListener('click', (e) => {
    const btn = e.target.closest('[data-action]');
    if (!btn) return;
    const id = Number(btn.dataset.id);
    switch (btn.dataset.action) {
      case 'edit-class':
        editClass(id);
        break;
      case 'delete-class':
        deleteClass(id);
        break;
      case 'edit-student':
        editStudent(id);
        break;
      case 'delete-student':
        deleteStudent(id);
        break;
      case 'reset-pw':
        resetUserPassword(id);
        break;
      case 'view-answers':
        openAnswerModal(id);
        break;
    }
  });

  document.querySelectorAll('.nav-btn').forEach((btn) => {
    btn.addEventListener('click', () => switchSection(btn.dataset.nav));
  });

  document.querySelectorAll('.subtab-btn').forEach((btn) => {
    btn.addEventListener('click', () => {
      const tab = btn.dataset.tab;
      $('tab-students').classList.toggle('hidden', tab !== 'students');
      $('tab-items').classList.toggle('hidden', tab !== 'items');
      document.querySelectorAll('.subtab-btn').forEach((b) => {
        const active = b.dataset.tab === tab;
        b.className = `subtab-btn px-4 py-2 text-sm font-semibold border-b-2 ${
          active ? 'border-indigo-600 text-indigo-600' : 'border-transparent text-slate-500 hover:text-slate-700'
        }`;
      });
    });
  });

  $('exam-select').addEventListener('change', (e) => {
    showDashboardWarnings([]);
    if (e.target.value) loadExamDetail(e.target.value);
  });

  $('delete-exam-btn').addEventListener('click', async () => {
    if (!state.currentExam) return;
    if (!confirm('Hapus hasil ujian ini?')) return;
    try {
      await api(`/api/exams/${state.currentExam.exam.id}`, { method: 'DELETE' });
      showDashboardWarnings([]);
      showToast('Ujian dihapus');
      await loadExams();
    } catch (err) {
      showToast(err.message, 'error');
    }
  });

  $('download-template-btn').addEventListener('click', () => {
    const classID = $('template-class-select').value;
    if (!classID) {
      showToast('Pilih kelas terlebih dahulu', 'error');
      return;
    }
    window.location.href = `/api/classes/${classID}/template`;
  });

  $('gen-pg-weight').addEventListener('input', (e) => {
    const v = Math.max(0, Math.min(100, Number(e.target.value) || 0));
    $('gen-essay-weight').value = String(100 - v);
  });

  $('gen-essay-weight').addEventListener('input', (e) => {
    const v = Math.max(0, Math.min(100, Number(e.target.value) || 0));
    $('gen-pg-weight').value = String(100 - v);
  });

  $('generate-exam-form').addEventListener('submit', async (e) => {
    e.preventDefault();
    const formData = new FormData(e.target);

    try {
      const res = await api('/api/exams/generate', {
        method: 'POST',
        body: formData,
      });
      e.target.reset();
      $('gen-pg-weight').value = '100';
      $('gen-essay-weight').value = '0';
      switchSection('dashboard');
      await loadExams(res.exam_id);
      if (res.warnings && res.warnings.length) {
        showDashboardWarnings(res.warnings);
        showToast(`Ujian dikoreksi (${res.warnings.length} peringatan)`, 'warning');
      } else {
        showDashboardWarnings([]);
        showToast('Koreksi & analisis butir soal selesai!');
      }
    } catch (err) {
      showToast(err.message, 'error');
    }
  });

  // Admin Master Data Forms
  $('create-class-form').addEventListener('submit', async (e) => {
    e.preventDefault();
    const fd = new FormData(e.target);
    try {
      await api('/api/admin/classes', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: fd.get('name'), academic_year: fd.get('academic_year') }),
      });
      e.target.reset();
      showToast('Kelas ditambahkan');
      await loadClasses();
    } catch (err) {
      showToast(err.message, 'error');
    }
  });

  $('create-user-form').addEventListener('submit', async (e) => {
    e.preventDefault();
    const fd = new FormData(e.target);
    try {
      await api('/api/admin/users', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          name: fd.get('name'),
          email: fd.get('email'),
          password: fd.get('password'),
          role: fd.get('role'),
        }),
      });
      e.target.reset();
      showToast('Akun berhasil dibuat');
      await loadUsers();
    } catch (err) {
      showToast(err.message, 'error');
    }
  });

  $('master-student-class-select').addEventListener('change', (e) => {
    loadMasterStudents(e.target.value);
  });

  $('create-student-form').addEventListener('submit', async (e) => {
    e.preventDefault();
    const classID = $('master-student-class-select').value;
    if (!classID) return showToast('Pilih kelas dulu', 'error');
    const fd = new FormData(e.target);
    try {
      await api(`/api/admin/classes/${classID}/students`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ nis: fd.get('nis'), full_name: fd.get('full_name') }),
      });
      e.target.reset();
      showToast('Siswa ditambahkan');
      await loadClasses();
    } catch (err) {
      showToast(err.message, 'error');
    }
  });

  $('import-students-form').addEventListener('submit', async (e) => {
    e.preventDefault();
    const classID = $('master-student-class-select').value;
    if (!classID) return showToast('Pilih kelas dulu', 'error');
    const fd = new FormData(e.target);
    try {
      const res = await api(`/api/admin/classes/${classID}/students/import`, {
        method: 'POST',
        body: fd,
      });
      e.target.reset();
      showToast(`${res.imported_count} siswa berhasil diimpor`);
      await loadClasses();
    } catch (err) {
      showToast(err.message, 'error');
    }
  });

  bootstrap();
});
