(function () {
  console.log('Скрипт загружен');
  
  const chatLog = document.getElementById('chatLog');
  const chatInput = document.getElementById('chatInput');
  const btnChat = document.getElementById('btnChat');

  console.log('Найденные элементы:', { chatLog, chatInput, btnChat });

  // Проверка, что элементы найдены
  if (!chatLog || !chatInput || !btnChat) {
    console.error('Не найдены необходимые элементы DOM:', { chatLog, chatInput, btnChat });
    return;
  }

  console.log('Элементы найдены, привязываю обработчики');

  // Генерируем новый thread_id при каждой загрузке страницы
  function generateThreadId() {
    // Используем crypto.randomUUID() если доступен, иначе fallback
    if (typeof crypto !== 'undefined' && crypto.randomUUID) {
      return crypto.randomUUID();
    }
    // Fallback для старых браузеров
    return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, function(c) {
      const r = Math.random() * 16 | 0;
      const v = c === 'x' ? r : (r & 0x3 | 0x8);
      return v.toString(16);
    });
  }

  const threadId = generateThreadId();
  console.log('Сгенерирован новый thread_id:', threadId);

  function addMessage(who, text) {
    const div = document.createElement('div');
    div.className = 'msg ' + who;
    div.innerHTML = '<div class="who">' + (who === 'user' ? 'Вы' : 'Ассистент') + '</div><div class="text"></div>';
    div.querySelector('.text').textContent = text;
    chatLog.appendChild(div);
    chatLog.scrollTop = chatLog.scrollHeight;
  }

  btnChat.addEventListener('click', function(e) {
    console.log('Кнопка нажата!', e);
    sendChat();
  });
  
  chatInput.addEventListener('keydown', function (e) {
    if (e.key === 'Enter') {
      console.log('Enter нажат');
      sendChat();
    }
  });

  async function sendChat() {
    console.log('sendChat вызван');
    const text = chatInput.value.trim();
    console.log('Текст:', text);
    if (!text) {
      console.log('Текст пустой, выхожу');
      return;
    }
    chatInput.value = '';
    addMessage('user', text);
    btnChat.disabled = true;
    try {
      console.log('Отправляю запрос на /chat, thread_id:', threadId);
      const res = await fetch('/chat', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ 
          message: text,
          thread_id: threadId 
        }),
      });
      console.log('Ответ получен:', res.status);
      if (!res.ok) {
        const t = await res.text();
        throw new Error(t || res.statusText);
      }
      const data = await res.json();
      console.log('Данные получены:', data);
      addMessage('assistant', data.reply || '');
    } catch (e) {
      console.error('Ошибка отправки сообщения:', e);
      addMessage('assistant', 'Ошибка: ' + e.message);
    } finally {
      btnChat.disabled = false;
    }
  }
  
  console.log('Инициализация завершена');
})();
