import {useSelector} from 'react-redux';
import type {RootState} from '../store';
const useCountNote = (category: string) => useSelector((state: RootState) => state.categories.categories.find(item => String(item.categoryKey) === category || item.categoryTitle === category)?.noteCount ?? 0);
export default useCountNote;
