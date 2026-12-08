"use client";

import * as React from "react";
import { type AppLocale, defaultLocale } from "./locales";

const RoutedLocaleContext = React.createContext<AppLocale>(defaultLocale);

export const RoutedLocaleProvider = RoutedLocaleContext.Provider;

export function useRoutedLocale(): AppLocale {
	return React.useContext(RoutedLocaleContext);
}
