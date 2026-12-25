import type { components } from "./api-types";

export type ErrorCode = components["schemas"]["ErrorCode"];

export class ApiError extends Error {
  constructor(
    public readonly status: number,
    public readonly code: ErrorCode | null = null,
    public readonly retryAfterMs: number | null = null,
  ) {
    super(code ? `HTTP ${status} ${code}` : `HTTP ${status}`);
    this.name = "ApiError";
  }
}

export type ErrorText = {
  title: string;
  hint: string;
  /** Reloading the page is the way out, for example to sign in again. */
  reload?: boolean;
};

const autoRetry = "Панель повторяет запрос сама.";

export function describeRequestError(error: unknown): ErrorText {
  if (error instanceof ApiError) {
    const { status } = error;
    if (status === 401)
      return {
        title: "Нужно войти заново",
        hint: "Прокси перед панелью запросил авторизацию. Обновите страницу и войдите.",
        reload: true,
      };
    if (status === 403)
      return {
        title: "Доступ запрещён",
        hint: "У вас нет прав на эти данные. Обратитесь к администратору стенда.",
      };
    if (status === 429)
      return {
        title: "Слишком много запросов",
        hint: "Сервер ограничил частоту. Подождите минуту: панель повторит запрос сама.",
      };
    if (status === 404)
      return {
        title: "Данные не найдены",
        hint: "Проверьте адрес или вернитесь к списку задач.",
      };
    if (status === 502 || status === 503 || status === 504)
      return {
        title: "Сервер мониторинга недоступен",
        hint: `${autoRetry} Если ошибка не проходит, проверьте, что server и база данных запущены.`,
      };
    if (status >= 500)
      return {
        title: "Ошибка на сервере мониторинга",
        hint: `${autoRetry} Если ошибка не проходит, посмотрите логи server.`,
      };
    return {
      title: "Сервер отклонил запрос",
      hint: `Код ответа ${status}. Сбросьте фильтры или обновите страницу.`,
    };
  }
  if (error instanceof Error && error.name === "TimeoutError")
    return {
      title: "Сервер не ответил вовремя",
      hint: `${autoRetry} Если ошибка не проходит, проверьте нагрузку на сервер и базу данных.`,
    };
  if (error instanceof SyntaxError)
    return {
      title: "Вместо данных пришёл другой ответ",
      hint: "Возможно, прокси просит войти заново. Обновите страницу.",
      reload: true,
    };
  if (error instanceof TypeError)
    return {
      title: "Нет связи с сервером",
      hint: `Проверьте сеть или VPN. ${autoRetry}`,
    };
  return {
    title: "Не удалось загрузить данные",
    hint: "Повторите запрос или обновите страницу.",
  };
}
